package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Rookyard/docmove/internal/preview"
	"github.com/Rookyard/docmove/internal/rewrite"
)

func TestExtractCLI(t *testing.T) {
	dir := t.TempDir()
	readme := put(t, dir, "README.md", "# Guide\n\n## Install\n\n![Diagram](assets/setup.png)\n\n## Usage\n\nKeep this.\n")
	note := put(t, dir, "notes.md", "[Setup](README.md#install)\n")
	put(t, dir, "assets/setup.png", "test image")
	dest := filepath.Join(dir, "docs", "install.md")
	if err := os.Chmod(readme, 0o640); err != nil {
		t.Fatal(err)
	}

	runCLI := func(flags ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		args := append([]string{"extract", "--root", dir, "README.md#install", "docs/install.md"}, flags...)
		code := run(args, &stdout, &stderr, rewrite.Extract)
		return code, stdout.String(), stderr.String()
	}

	code, preview, stderr := runCLI()
	if code != 0 {
		t.Fatalf("preview: %d: %s", code, stderr)
	}
	for _, line := range []string{
		"--- a/README.md\n+++ b/README.md\n",
		"--- /dev/null\n+++ b/docs/install.md\n",
		"+![Diagram](../assets/setup.png)",
		"+[Setup](docs/install.md#install)",
	} {
		if !strings.Contains(preview, line) {
			t.Errorf("preview missing %q:\n%s", line, preview)
		}
	}
	if explicit, again, _ := runCLI("--dry-run"); explicit != 0 || preview != again {
		t.Fatal("--dry-run didn't match the default preview")
	}
	if _, err := os.Stat(filepath.Dir(dest)); !os.IsNotExist(err) {
		t.Fatalf("preview touched the destination directory: %v", err)
	}
	assertFile(t, note, "[Setup](README.md#install)\n")

	if code, _, stderr := runCLI("--apply"); code != 0 {
		t.Fatalf("apply: %d: %s", code, stderr)
	}
	assertFile(t, readme, "# Guide\n\n## Usage\n\nKeep this.\n")
	assertFile(t, note, "[Setup](docs/install.md#install)\n")
	assertFile(t, dest, "## Install\n\n![Diagram](../assets/setup.png)\n\n")

	if runtime.GOOS != "windows" {
		for _, name := range []string{readme, dest} {
			info, err := os.Stat(name)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0o640 {
				t.Errorf("%s: mode %o, want 640", name, got)
			}
		}
	}
	if code, _, err := runCLI("--apply"); code == 0 || !strings.Contains(err, "already exists") {
		t.Fatalf("expected existing-destination error, got %d: %s", code, err)
	}
}

func TestCLIRootSafety(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	put(t, dir, "README.md", "## Install\n")
	put(t, dir, "vendor/readme.md", "skip me\n")
	put(t, dir, ".private/readme.md", "skip me\n")
	put(t, dir, "node_modules/readme.md", "skip me\n")
	put(t, dir, "not-doc.txt", "skip me\n")
	put(t, outside, "README.md", "## Install\n")
	fake := func(files map[string][]byte, source, slug, dest string) (map[string][]byte, []string, error) {
		if len(files) != 1 || files["README.md"] == nil {
			t.Fatalf("unexpected files scanned: %v", files)
		}
		return nil, nil, nil
	}
	var stdout, stderr bytes.Buffer
	call := func(dir, source, dest string, plan func(map[string][]byte, string, string, string) (map[string][]byte, []string, error)) int {
		stdout.Reset()
		stderr.Reset()
		return run([]string{"extract", "--root", dir, source, dest}, &stdout, &stderr, plan)
	}
	if code := call(dir, "README.md#install", "docs/install.md", fake); code != 0 {
		t.Fatalf("scan: %d: %s", code, &stderr)
	}
	for _, dest := range []string{"../install.md", "/install.md", "docs/../install.md", "C:/install.md", ".git/install.md"} {
		if code := call(dir, "README.md#install", dest, fake); code != 2 {
			t.Errorf("%q: expected usage error, got %d (%s)", dest, code, &stderr)
		}
	}
	link := filepath.Join(dir, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, test := range []struct{ root, source, dest string }{
		{dir, "linked/README.md#install", "new.md"},
		{dir, "README.md#install", "linked/new.md"},
		{link, "README.md#install", "new.md"},
	} {
		if code := call(test.root, test.source, test.dest, fake); code != 1 || !strings.Contains(stderr.String(), "symlink") {
			t.Errorf("expected symlink error, got %d: %s", code, &stderr)
		}
	}
}

func TestCLIRefusesStalePlan(t *testing.T) {
	for _, changed := range []string{"README.md", "new.md"} {
		t.Run(changed, func(t *testing.T) {
			dir := t.TempDir()
			put(t, dir, "README.md", "## Install\n")
			var stdout, stderr bytes.Buffer
			plan := func(files map[string][]byte, source, slug, dest string) (map[string][]byte, []string, error) {
				result, warnings, err := rewrite.Extract(files, source, slug, dest)
				put(t, dir, changed, "an edit made during planning\n")
				return result, warnings, err
			}
			code := run([]string{"extract", "--root", dir, "README.md#install", "new.md", "--apply"}, &stdout, &stderr, plan)
			if code != 1 {
				t.Fatalf("wanted an apply error, got %d: %s", code, &stderr)
			}
			assertFile(t, filepath.Join(dir, changed), "an edit made during planning\n")
			if changed == "README.md" {
				if _, err := os.Stat(filepath.Join(dir, "new.md")); !os.IsNotExist(err) {
					t.Fatalf("stale plan created destination: %v", err)
				}
			}
		})
	}
}

func TestPreviewMissingFinalNewline(t *testing.T) {
	var out bytes.Buffer
	if err := preview.WriteDiff(&out, map[string][]byte{"doc.md": []byte("before")}, map[string][]byte{"doc.md": []byte("after")}, []string{"doc.md"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "-before\n\\ No newline at end of file\n+after\n\\ No newline at end of file\n") {
		t.Fatalf("incorrect diff for files without a trailing newline:\n%s", &out)
	}
}

func put(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertFile(t *testing.T, path, expected string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != expected {
		t.Fatalf("%s:\ngot  %q\nwant %q", path, got, expected)
	}
}

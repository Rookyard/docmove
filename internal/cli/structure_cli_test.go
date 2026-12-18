package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rookyard/docmove/internal/rewrite"
)

func runStructureCLI(root, verb string, args ...string) (int, string, string) {
	var out, err bytes.Buffer
	code := run(append([]string{verb, "--root", root}, args...), &out, &err, rewrite.Extract)
	return code, out.String(), err.String()
}

func TestMergeCLI(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "new destination"
		if existing {
			name = "existing destination"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			install := put(t, root, "install.md", "# Install\n\n![Icon](assets/logo.png)\n")
			usage := put(t, root, "usage.md", "# Usage\n\nUse the command.\n")
			put(t, root, "assets/logo.png", "test image")
			index := put(t, root, "README.md", "[install](install.md#install) and [usage](usage.md)\n")
			if existing {
				put(t, root, "docs/guide.md", "# Guide\n\nThe original guide.\n")
			}
			args := []string{"install.md", "usage.md", "docs/guide.md"}
			code, preview, stderr := runStructureCLI(root, "merge", args...)
			if code != 0 {
				t.Fatalf("preview: %d: %s", code, stderr)
			}
			for _, want := range []string{
				"--- a/install.md\n+++ /dev/null",
				"--- a/usage.md\n+++ /dev/null",
				"+++ b/docs/guide.md",
				"+![Icon](../assets/logo.png)",
				"+[install](docs/guide.md#install) and [usage](docs/guide.md#usage)",
			} {
				if !strings.Contains(preview, want) {
					t.Errorf("missing %q from preview:\n%s", want, preview)
				}
			}
			assertFile(t, install, "# Install\n\n![Icon](assets/logo.png)\n")
			assertFile(t, usage, "# Usage\n\nUse the command.\n")
			assertFile(t, index, "[install](install.md#install) and [usage](usage.md)\n")
			if code, again, _ := runStructureCLI(root, "merge", append(args, "--dry-run")...); code != 0 || again != preview {
				t.Fatal("explicit dry run did not match default")
			}
			code, _, stderr = runStructureCLI(root, "merge", append(args, "--apply")...)
			if code != 0 {
				t.Fatalf("apply: %d: %s", code, stderr)
			}
			for _, old := range []string{install, usage} {
				if _, err := os.Lstat(old); !os.IsNotExist(err) {
					t.Fatalf("source %s was not removed: %v", old, err)
				}
			}
			assertFile(t, index, "[install](docs/guide.md#install) and [usage](docs/guide.md#usage)\n")
			content, err := os.ReadFile(filepath.Join(root, "docs", "guide.md"))
			if err != nil {
				t.Fatal(err)
			}
			guide := string(content)
			if !strings.Contains(guide, "![Icon](../assets/logo.png)") || strings.Index(guide, "# Install") < 0 ||
				strings.Index(guide, "# Install") >= strings.Index(guide, "# Usage") {
				t.Errorf("merged document contents:\n%s", guide)
			}
			if strings.Contains(guide, "The original guide.") != existing {
				t.Errorf("existing destination content did not carry over:\n%s", guide)
			}
		})
	}
}

func TestRelocateCLI(t *testing.T) {
	root := t.TempDir()
	old := "# Original\n\n## Setup\n\nMoved instructions.\n\n## Keep\n\nDon't move this.\n"
	source := put(t, root, "README.md", old)
	dest := put(t, root, "docs/guide.md", "# Guide\n\n## Setup\n\nOriginal instructions.\n")
	note := put(t, root, "note.md", "[moved instructions](README.md#setup) and [original](README.md)\n")
	args := []string{"README.md#setup", "docs/guide.md"}
	code, diff, stderr := runStructureCLI(root, "relocate", args...)
	if code != 0 {
		t.Fatalf("preview: %d: %s", code, stderr)
	}
	for _, want := range []string{
		"--- a/docs/guide.md\n+++ b/docs/guide.md",
		"+[moved instructions](docs/guide.md#setup-1) and [original](README.md)",
	} {
		if !strings.Contains(diff, want) {
			t.Errorf("missing %q from preview:\n%s", want, diff)
		}
	}
	assertFile(t, source, old)
	assertFile(t, dest, "# Guide\n\n## Setup\n\nOriginal instructions.\n")
	code, _, stderr = runStructureCLI(root, "relocate", append(args, "--apply")...)
	if code != 0 {
		t.Fatalf("apply: %d: %s", code, stderr)
	}
	assertFile(t, source, "# Original\n\n## Keep\n\nDon't move this.\n")
	assertFile(t, note, "[moved instructions](docs/guide.md#setup-1) and [original](README.md)\n")
}

func TestStructureCLISafety(t *testing.T) {
	root := t.TempDir()
	start := "# Install\n\nRun this installer.\n"
	source := put(t, root, "docs/install.md", start)
	put(t, root, "mkdocs.yml", "site_name: Test\nnav:\n  - Install: install.md\n")
	for _, test := range []struct {
		verb string
		args []string
		code int
		want string
	}{
		{"merge", []string{"docs/install.md", "docs/INSTALL.md", "--apply"}, 2, "distinct"},
		{"merge", []string{"docs/install.md", "../outside.md", "--apply"}, 2, "relative Markdown"},
		{"relocate", []string{"docs/install.md#install", "docs/missing.md", "--apply"}, 1, "not a regular Markdown"},
		{"merge", []string{"docs/install.md", "docs/guide.md", "--apply"}, 1, "MkDocs navigation"},
	} {
		code, _, stderr := runStructureCLI(root, test.verb, test.args...)
		if code != test.code || !strings.Contains(stderr, test.want) {
			t.Errorf("%s %v: expected %d %q, got %d %q", test.verb, test.args, test.code, test.want, code, stderr)
		}
		assertFile(t, source, start)
	}
}

func TestStructuralApplyRefusesChangedSource(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "source.md", "New text written after planning.\n")
	dest := put(t, dir, "dest.md", "# Guide\n")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	before := map[string][]byte{"source.md": []byte("# Old text\n"), "dest.md": []byte("# Guide\n")}
	after := map[string][]byte{"dest.md": []byte("# Guide\n\n# Old text\n")}
	if err := applyStructuralChanges(root, before, after, []string{"source.md"}); err == nil || !strings.Contains(err.Error(), "changed since it was read") {
		t.Fatalf("expected changed-source error, got %v", err)
	}
	assertFile(t, filepath.Join(dir, "source.md"), "New text written after planning.\n")
	assertFile(t, dest, "# Guide\n")
}

func TestStructuralPreviewShowsEmptyFiles(t *testing.T) {
	var diff bytes.Buffer
	err := previewStructuralChanges(&diff, map[string][]byte{"old.md": nil}, map[string][]byte{"new.md": nil}, []string{"old.md"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"diff --git a/new.md b/new.md\nnew file mode",
		"diff --git a/old.md b/old.md\ndeleted file mode",
	} {
		if !strings.Contains(diff.String(), want) {
			t.Fatalf("missing %q from diff:\n%s", want, &diff)
		}
	}
}

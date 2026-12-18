package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/Rookyard/docmove/internal/rewrite"
)

func runRefactor(t *testing.T, root string, flags ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append([]string{"refactor", "--root", root}, flags...)
	code := run(args, &stdout, &stderr, rewrite.Extract)
	return code, stdout.String(), stderr.String()
}

func refactorBody(topic string, count int) string {
	var body strings.Builder
	for step := 1; step <= count; step++ {
		fmt.Fprintf(&body, "Step %d for %s: confirm the expected settings, check the output, and record any changes.\n\n", step, topic)
	}
	return body.String()
}

func assertRefactorAbsent(t *testing.T, dir, name string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name))); !os.IsNotExist(err) {
		t.Fatalf("%s should not exist: %v", name, err)
	}
}

func countRefactorPointers(src []byte, dest string) int {
	count := 0
	for _, link := range markdown.LinkSpans(src) {
		file, _, _ := strings.Cut(strings.TrimPrefix(link.Target, "./"), "#")
		if file == dest {
			count++
		}
	}
	return count
}

func TestRefactorPreviewAndApply(t *testing.T) {
	dir := t.TempDir()
	start := "# Guide\n\n[Install](#installation) before following the rest of the guide.\n\n"
	installation := "## Installation\n\n![Layout](images/layout.svg)\n\n" +
		refactorBody("installation", 55) +
		"### First run\n\nCheck the output for the current session.\n\n"
	usage := "## Usage\n\n" + refactorBody("usage", 32)
	readme := put(t, dir, "README.md", start+installation+usage)
	note := put(t, dir, "notes.md", "[First run](README.md#first-run)\n")
	put(t, dir, "images/layout.svg", "<svg/>")

	code, diff, stderr := runRefactor(t, dir)
	if code != 0 {
		t.Fatalf("preview: code %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "README.md#installation") || !strings.Contains(stderr, "docs/installation.md") ||
		strings.Contains(diff, "Proposed:") {
		t.Fatalf("expected the proposal on stderr, not in the diff: %q", stderr)
	}
	for _, want := range []string{
		"--- a/README.md\n+++ b/README.md\n",
		"--- /dev/null\n+++ b/docs/installation.md\n",
		"+[First run](docs/installation.md#first-run)",
		"+![Layout](../images/layout.svg)",
	} {
		if !strings.Contains(diff, want) {
			t.Errorf("preview missing %q", want)
		}
	}
	if strings.Contains(diff, "+++ b/docs/usage.md") || strings.Contains(diff, "+++ b/docs/first-run.md") {
		t.Fatal("preview planned more than the parent section's move")
	}
	if exit, explicit, _ := runRefactor(t, dir, "--dry-run"); exit != 0 || explicit != diff {
		t.Fatal("explicit dry run did not match default preview")
	}
	assertFile(t, readme, start+installation+usage)
	assertFile(t, note, "[First run](README.md#first-run)\n")
	assertRefactorAbsent(t, dir, "docs")

	if code, _, stderr := runRefactor(t, dir, "--apply"); code != 0 {
		t.Fatalf("apply: code %d: %s", code, stderr)
	}
	gotReadme, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(gotReadme), "## Installation\n") || !strings.Contains(string(gotReadme), usage) ||
		!strings.Contains(string(gotReadme), "[Install](docs/installation.md#installation)") {
		t.Fatalf("the README did not keep Usage and fix its Installation link")
	}
	if got := countRefactorPointers(gotReadme, "docs/installation.md"); got != 1 {
		t.Fatalf("expected the existing README pointer to be reused, got %d pointers", got)
	}
	assertFile(t, note, "[First run](docs/installation.md#first-run)\n")
	assertFile(t, filepath.Join(dir, "docs", "installation.md"), strings.Replace(installation, "images/layout.svg", "../images/layout.svg", 1))
	assertRefactorAbsent(t, dir, "docs/usage.md")
	assertRefactorAbsent(t, dir, "docs/first-run.md")
}

func TestRefactorNoop(t *testing.T) {
	for name, markdown := range map[string]string{
		"short": "# Guide\n\n## Install\n\nRun the installer.\n",
		"quoted": "# Guide\n\n> ## Not a top-level section\n" +
			strings.Repeat("> Confirm the expected settings and document the result of the check.\n", 45),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			readme := put(t, dir, "README.md", markdown)
			put(t, dir, "notes.md", "## Notes\n\n"+refactorBody("notes", 50))
			code, stdout, stderr := runRefactor(t, dir, "--apply")
			if code != 0 || strings.Contains(stdout, "Updated ") || strings.Contains(stdout, "+++ ") ||
				!strings.Contains(stdout+stderr, "No safe refactor found") {
				t.Fatalf("expected a clean no-op: %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			assertFile(t, readme, markdown)
			assertRefactorAbsent(t, dir, "docs")
		})
	}
}

func TestRefactorSkipsExistingDestination(t *testing.T) {
	dir := t.TempDir()
	installation := "## Installation\n\n" + refactorBody("installation", 55)
	readme := put(t, dir, "README.md", "# Guide\n\n"+installation+"## Usage\n\n"+refactorBody("usage", 35))
	existing := put(t, dir, "docs/installation.md", "# Existing guide\n\nKeep this page untouched.\n")
	if code, _, stderr := runRefactor(t, dir, "--apply"); code != 0 {
		t.Fatalf("apply: code %d: %s", code, stderr)
	}
	assertFile(t, existing, "# Existing guide\n\nKeep this page untouched.\n")
	remaining, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(remaining), installation) || strings.Contains(string(remaining), "## Usage\n") {
		t.Fatal("expected the colliding candidate to be skipped in favor of Usage")
	}
	if got := countRefactorPointers(remaining, "docs/usage.md"); got != 1 {
		t.Fatalf("expected one new README pointer to the moved guide, got %d", got)
	}
	assertFile(t, filepath.Join(dir, "docs", "usage.md"), "## Usage\n\n"+refactorBody("usage", 35))
}

func TestRefactorSkipsUnsupportedCandidate(t *testing.T) {
	dir := t.TempDir()
	installation := "## Installation\n\n[Guide][guide]\n\n" + refactorBody("installation", 55)
	usage := "## Usage\n\n" + refactorBody("usage", 35)
	readme := put(t, dir, "README.md", "# Guide\n\n[guide]: guide.md\n\n"+installation+usage)
	code, _, stderr := runRefactor(t, dir, "--apply")
	if code != 0 {
		t.Fatalf("apply: code %d: %s", code, stderr)
	}
	remaining, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(remaining), installation) || strings.Contains(string(remaining), "## Usage\n") {
		t.Fatal("expected the unsupported candidate to be skipped in favor of Usage")
	}
	assertRefactorAbsent(t, dir, "docs/installation.md")
	assertFile(t, filepath.Join(dir, "docs", "usage.md"), usage)
}

func TestRefactorDoesNotUseSymlinkedDocs(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	markdown := "# Guide\n\nProject overview.\n\n## Installation\n\n" + refactorBody("installation", 32)
	readme := put(t, dir, "README.md", markdown)
	link := filepath.Join(dir, "docs")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, stdout, _ := runRefactor(t, dir, "--apply")
	if strings.Contains(stdout, "Updated ") {
		t.Fatalf("reported an update with a symlinked docs directory: %q", stdout)
	}
	assertFile(t, readme, markdown)
	assertRefactorAbsent(t, outside, "installation.md")
	if got, err := os.Readlink(link); err != nil || got != outside {
		t.Fatalf("docs link changed: %q, %v", got, err)
	}
}

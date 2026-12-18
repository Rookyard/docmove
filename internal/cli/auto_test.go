package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rookyard/docmove/internal/rewrite"
	"github.com/Rookyard/docmove/internal/workspace"
)

func autoFixture(t *testing.T, entries map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range entries {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAutoSplitAndKeepLinks(t *testing.T) {
	how := strings.Repeat("These are detailed setup instructions for a local development workspace. ", 35)
	more := strings.Repeat("These are examples of using the app after all setup is complete. ", 25)
	dir := autoFixture(t, map[string]string{
		"docs/guide.md": "# Guide\n\nStart here.\n\n## Installation\n\n" + how + "\n\n## Examples\n\n" + more + "\n",
		"README.md":     "# Example\n\n[Install](docs/guide.md#installation)\n",
	})
	var out, stderr bytes.Buffer
	args := []string{"refactor", "--root", dir, "--auto"}
	if code := run(args, &out, &stderr, rewrite.Extract); code != 0 {
		t.Fatalf("preview: %d: %s", code, &stderr)
	}
	target := filepath.Join(dir, "docs", "guide--installation.md")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("preview wrote a file: %v", err)
	}
	if !strings.Contains(out.String(), "+[Install](docs/guide--installation.md#installation)") || !strings.Contains(stderr.String(), "Split docs/guide.md#installation") {
		t.Fatalf("preview: %s\n%s", &out, &stderr)
	}
	out.Reset()
	stderr.Reset()
	if code := run(append(args, "--apply"), &out, &stderr, rewrite.Extract); code != 0 {
		t.Fatalf("apply: %d: %s", code, &stderr)
	}
	b, err := os.ReadFile(target)
	if err != nil || !bytes.Contains(b, []byte("## Installation")) {
		t.Fatalf("split file: %s %v", b, err)
	}
	old, err := os.ReadFile(filepath.Join(dir, "docs", "guide.md"))
	if err != nil || !bytes.Contains(old, []byte("[Installation](guide--installation.md)")) || bytes.Contains(old, []byte("## Installation")) {
		t.Fatalf("source: %s %v", old, err)
	}
	if code := run([]string{"check", "--root", dir}, &out, &stderr, rewrite.Extract); code != 0 {
		t.Fatalf("check: %d: %s\n%s", code, &out, &stderr)
	}
}

func TestAutoKeepsUnrelatedDocsAndPreviewsMerge(t *testing.T) {
	fixture := map[string]string{
		"guide.md":     "# Guide\n\n" + strings.Repeat("Settings and controls for the workspace. ", 9) + "\n",
		"guide-faq.md": "# Guide FAQ\n\n" + strings.Repeat("Questions about the guide and its controls. ", 7) + "\n",
		"other.md":     "# Other\n\n[FAQ](guide-faq.md#guide-faq)\n",
	}
	dir := autoFixture(t, fixture)
	var out, stderr bytes.Buffer
	args := []string{"refactor", "--auto", "--root", dir}
	if code := run(args, &out, &stderr, rewrite.Extract); code != 0 || !strings.Contains(stderr.String(), "Combine guide-faq.md into guide.md") {
		t.Fatalf("preview: %d: %s\n%s", code, &out, &stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "guide-faq.md")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if code := run(append(args, "--apply"), &out, &stderr, rewrite.Extract); code != 0 {
		t.Fatalf("apply: %d: %s", code, &stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "guide-faq.md")); !os.IsNotExist(err) {
		t.Fatalf("source should be consumed: %v", err)
	}
	if code := run([]string{"check", "--root", dir}, &out, &stderr, rewrite.Extract); code != 0 {
		t.Fatalf("check: %d: %s\n%s", code, &out, &stderr)
	}

	fixture["mkdocs.yml"] = "nav:\n  - FAQ: guide-faq.md\n"
	dir = autoFixture(t, fixture)
	out.Reset()
	stderr.Reset()
	if code := run([]string{"refactor", "--auto", "--root", dir}, &out, &stderr, rewrite.Extract); code != 0 || !strings.Contains(stderr.String(), "No safe changes") {
		t.Fatalf("nav guard: %d: %s", code, &stderr)
	}
}

func TestAutoRefusesNewBrokenLinks(t *testing.T) {
	dir := autoFixture(t, map[string]string{"guide.md": "# Guide\n"})
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	files, err := workspace.ReadDocs(root)
	if err != nil {
		t.Fatal(err)
	}
	if !addsBrokenLinks(root, files, &autoEdit{after: map[string][]byte{"guide.md": []byte("[Bad](missing.md)\n")}}) {
		t.Fatal("accepted a missing target")
	}
}

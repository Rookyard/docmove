package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateMoveNav(t *testing.T) {
	src := "site_name: guide/start.md\r\n" +
		"docs_dir: 'content/docs'\r\n" +
		"nav:\r\n" +
		"  - 'guide/start.md': guide/start.md#intro # keep this comment\r\n" +
		"  - Group:\r\n" +
		"    - Résumé: [\"guide/start.md?plain=yes#usage\", 'guide/start.md#faq']\r\n" +
		"    - External: https://example.com/guide/start.md\r\n" +
		"    - Root path: /guide/start.md\r\n" +
		"    - Unchanged: guide/other.md\r\n"
	want := strings.ReplaceAll(src, "guide/start.md#", "manual/quick.md#")
	want = strings.Replace(want, "guide/start.md?plain", "manual/quick.md?plain", 1)
	dir := t.TempDir()
	name := filepath.Join(dir, "mkdocs.yaml")
	if err := os.WriteFile(name, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	before, after, err := updateMoveNav(root, func(p string) string {
		if p == "content/docs/guide/start.md" {
			return "content/docs/manual/quick.md"
		}
		return p
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(before["mkdocs.yaml"]) != src || string(after["mkdocs.yaml"]) != want {
		t.Fatalf("updated YAML:\n%s\nwant:\n%s", after["mkdocs.yaml"], want)
	}
	got, err := os.ReadFile(name)
	if err != nil || !bytes.Equal(got, []byte(src)) {
		t.Fatalf("preview wrote to disk: %s, %v", got, err)
	}
}

func TestMkDocsNavPathsAndBlockers(t *testing.T) {
	mapPath := func(p string) string {
		switch p {
		case "docs/intro page.md":
			return "docs/guide/new page.md"
		case "docs/escape.md":
			return "outside.md"
		}
		return p
	}
	for _, test := range []struct {
		name, src, want, blocker string
	}{
		{"percent encoding", "nav: [intro%20page.md#hello]\n", "nav: [guide/new%20page.md#hello]\n", ""},
		{"BOM flow", "\ufeffnav: [intro%20page.md#hello]\n", "\ufeffnav: [guide/new%20page.md#hello]\n", ""},
		{"bare CR", "nav:\r  - intro%20page.md#hello\r", "nav:\r  - guide/new%20page.md#hello\r", ""},
		{"quoted spaces", "nav: [\"intro page.md#hello\"]\n", "nav: [\"guide/new page.md#hello\"]\n", ""},
		{"plain to quoted", "nav:\n  - intro page.md#hello\n", "nav:\n  - \"guide/new page.md#hello\"\n", ""},
		{"implicit nav", "docs_dir: !ENV DOCS\n", "docs_dir: !ENV DOCS\n", ""},
		{"outside docs dir", "nav: [escape.md]\n", "", "outside docs_dir"},
		{"invalid docs dir", "docs_dir: ../elsewhere\nnav: [escape.md]\n", "", "literal path"},
		{"dynamic docs dir", "docs_dir: !ENV DOCS\nnav: [escape.md]\n", "", "literal path"},
		{"nav alias", "other: &pages [escape.md]\nnav: *pages\n", "", "aliases"},
		{"duplicate key", "nav: [escape.md]\nnav: []\n", "", "duplicate nav"},
		{"syntax error", "nav: [\n", "", "yaml:"},
	} {
		t.Run(test.name, func(t *testing.T) {
			out, err := rewriteMkDocsNav([]byte(test.src), ".", mapPath)
			if test.blocker != "" {
				if err == nil || !strings.Contains(err.Error(), test.blocker) {
					t.Fatalf("error = %v, want %q", err, test.blocker)
				}
			} else if err != nil || string(out) != test.want {
				t.Fatalf("got %s (%v), want %s", out, err, test.want)
			}
		})
	}
}

func TestMoveUpdatesNestedMkDocsNav(t *testing.T) {
	dir := t.TempDir()
	config := "docs/en/mkdocs.yml"
	src := "docs/en/pages/tutorial/index.md"
	dst := "docs/en/pages/tutorial/quickstart.md"
	other := "docs/es/mkdocs.yml"
	before := "docs_dir: pages\nnav:\n  - Tutorial: tutorial/index.md#start # keep\n"
	after := strings.Replace(before, "index.md#", "quickstart.md#", 1)
	putMove(t, dir, src, "# Start\n", 0o644)
	putMove(t, dir, config, before, 0o644)
	putMove(t, dir, other, before, 0o644)
	putMove(t, dir, "README.md", "[start]("+src+"#start)\n", 0o644)

	out, errout, status := callMove(dir, src, dst, "--dry-run")
	if status != 0 || errout != "" || !strings.Contains(out, "--- a/"+config) ||
		!strings.Contains(out, "+  - Tutorial: tutorial/quickstart.md#start # keep") {
		t.Fatalf("unexpected preview (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveFile(t, dir, config, before)
	assertMoveMissing(t, dir, dst)

	out, errout, status = callMove(dir, src, dst, "--apply")
	if status != 0 || errout != "" {
		t.Fatalf("unexpected apply (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveFile(t, dir, config, after)
	assertMoveFile(t, dir, other, before)
	assertMoveFile(t, dir, dst, "# Start\n")
	assertMoveFile(t, dir, "README.md", "[start]("+dst+"#start)\n")
	assertMoveMissing(t, dir, src)

	_, errout, status = callMove(dir, dst, "docs/quickstart.md", "--apply")
	if status == 0 || !strings.Contains(errout, "outside docs_dir") {
		t.Fatalf("expected refusal to break nested navigation (%d): %s", status, errout)
	}
	assertMoveFile(t, dir, config, after)
	assertMoveFile(t, dir, dst, "# Start\n")
	assertMoveMissing(t, dir, "docs/quickstart.md")
}

func TestMoveRefusesFolderContainingMkDocsConfig(t *testing.T) {
	dir := t.TempDir()
	name := "sites/en/mkdocs.yml"
	putMove(t, dir, name, "site_name: Example\n", 0o644)
	_, errout, status := callMove(dir, "sites", "moved", "--apply")
	if status == 0 || !strings.Contains(errout, "cannot move MkDocs config") {
		t.Fatalf("expected refusal to move nested config (%d): %s", status, errout)
	}
	assertMoveFile(t, dir, name, "site_name: Example\n")
	assertMoveMissing(t, dir, "moved")
}

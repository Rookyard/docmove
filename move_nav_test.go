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
			out, err := rewriteMkDocsNav([]byte(test.src), mapPath)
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

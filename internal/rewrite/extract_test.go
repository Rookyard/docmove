package rewrite

import (
	"bytes"
	"strings"
	"testing"
)

func TestExtractRebasesAndRepairs(t *testing.T) {
	files := map[string][]byte{
		"README.md":      []byte("# Project\n\n[Jump](#installation)\n\n## Installation\n\n![Icon](assets/wrench.svg)\n[After](#usage)\n[Sub](#windows)\n\n### Windows\n\nRun setup.\n\n## Usage\n\nKeep this.\n"),
		"notes/setup.md": []byte("[Install](../README.md#installation)\n[Windows](../README.md#windows)\n[Unchanged](../README.md#usage)\n"),
	}
	out, warnings, err := Extract(files, "README.md", "installation", "docs/install.md")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("extract: %v, %v", err, warnings)
	}
	want := map[string]string{
		"README.md":       "# Project\n\n[Jump](docs/install.md#installation)\n\n## Usage\n\nKeep this.\n",
		"docs/install.md": "## Installation\n\n![Icon](../assets/wrench.svg)\n[After](../README.md#usage)\n[Sub](#windows)\n\n### Windows\n\nRun setup.\n\n",
		"notes/setup.md":  "[Install](../docs/install.md#installation)\n[Windows](../docs/install.md#windows)\n[Unchanged](../README.md#usage)\n",
	}
	for name, body := range want {
		if string(out[name]) != body {
			t.Errorf("%s:\ngot %q\nwant %q", name, out[name], body)
		}
	}
	if !bytes.Contains(files["README.md"], []byte("## Installation")) {
		t.Fatal("input was modified")
	}
}

func TestExtractDuplicateAnchors(t *testing.T) {
	files := map[string][]byte{
		"README.md": []byte("# Guide\n\n## Move\n\n### Example\n\nFirst.\n\n## Keep\n\n### Example\n\nSecond.\n"),
		"more.md":   []byte("[First](README.md#example)\n[Second](README.md#example-1)\n"),
	}
	out, warnings, err := Extract(files, "README.md", "move", "moved.md")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("extract: %v, %v", err, warnings)
	}
	if got := string(out["more.md"]); got != "[First](moved.md#example)\n[Second](README.md#example)\n" {
		t.Fatalf("links: %q", got)
	}
}

func TestExtractReferenceSafety(t *testing.T) {
	for _, original := range []string{
		"# Intro\n\n## Move\n\n[Help][guide]\n\n## Stay\n\n[guide]: guide.md\n",
		"# Intro\n\n## Move\n\n[guide]: guide.md\n\n## Stay\n\n[Help][guide]\n",
		"# Intro\n\n## Move\n\n[home]: <>\n\n## Stay\n\n[Home][home]\n",
	} {
		files := map[string][]byte{"README.md": []byte(original)}
		if _, _, err := Extract(files, "README.md", "move", "docs/moved.md"); err == nil || !strings.Contains(err.Error(), "reference") {
			t.Fatalf("expected reference error, got %v", err)
		}
	}
}

func TestExtractLeavesCodeAndExternalLinks(t *testing.T) {
	files := map[string][]byte{
		"README.md": []byte("# Intro\n\n## Move\n\n~~~md\n[x](#stay)\n~~~\n\n[Home](https://example.test/README.md#stay)\n\n## Stay\n\nOk.\n"),
	}
	out, warnings, err := Extract(files, "README.md", "move", "docs/moved.md")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("extract: %v, %v", err, warnings)
	}
	moved := string(out["docs/moved.md"])
	if !strings.Contains(moved, "[x](#stay)") || !strings.Contains(moved, "[Home](https://example.test/README.md#stay)") {
		t.Fatalf("unexpected links: %q", moved)
	}
}

func TestExtractReportsUnknownAnchor(t *testing.T) {
	files := map[string][]byte{
		"README.md": []byte("# Intro\n\n## Move\n\n[Unknown](#missing)\n\n## Stay\n\nOk.\n"),
	}
	out, warnings, err := Extract(files, "README.md", "move", "docs/moved.md")
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "README.md:5") {
		t.Fatalf("extract: %v, %v", err, warnings)
	}
	if !strings.Contains(string(out["docs/moved.md"]), "[Unknown](../README.md#missing)") {
		t.Fatal("unresolved anchor should continue to address its original file")
	}
}

func TestRetargetEscapesMarkdownDestination(t *testing.T) {
	got, warning := retarget("assets/logo%20(1).svg?q=round(yes)&amp;copy;=true", "README.md", "docs/install.md", "README.md", nil)
	want := "../assets/logo%20%281%29.svg?q=round%28yes%29&amp;copy;=true"
	if got != want || warning != "" {
		t.Fatalf("got %q, %q; want %q", got, warning, want)
	}
}

func TestRetargetPreservesQueryNames(t *testing.T) {
	got, warning := retarget("assets/file.svg?x=1&copy=true", "README.md", "docs/install.md", "README.md", nil)
	want := "../assets/file.svg?x=1&amp;copy=true"
	if got != want || warning != "" {
		t.Fatalf("got %q, %q; want %q", got, warning, want)
	}
}

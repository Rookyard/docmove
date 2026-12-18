package main

import (
	"strings"
	"testing"
)

func TestMergeDocsRemapsLinksAcrossInputs(t *testing.T) {
	files := map[string][]byte{
		"docs/combined.md": []byte("# Setup\r\n\r\n[First](#setup)\r\n[Old command](../old/one.md#commands)\r\n"),
		"old/one.md":       []byte("# Setup\n\n[Self](#setup)\n[Fast](two.md#setup)\n![Icon](images/icon.png)\n\n## Commands\n"),
		"old/two.md":       []byte("# Setup\n\n[Back](one.md?view=full&copy=true#setup)\n"),
		"README.md":        []byte("[Older](old/one.md)\n[Later](/old/two.md#setup)\n[First](docs/combined.md#setup)\n"),
	}
	out, warnings, err := mergeDocs(files, []string{"old/one.md", "old/two.md"}, "docs/combined.md")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("merge: %v, %v", err, warnings)
	}
	want := "# Setup\r\n\r\n[First](#setup)\r\n[Old command](#commands)\r\n\r\n" +
		"# Setup\n\n[Self](#setup-1)\n[Fast](#setup-2)\n![Icon](../old/images/icon.png)\n\n## Commands\n\r\n" +
		"# Setup\n\n[Back](?view=full&amp;copy=true#setup-1)\n"
	if got := string(out["docs/combined.md"]); got != want {
		t.Fatalf("combined document:\n got %q\nwant %q", got, want)
	}
	if got := string(out["README.md"]); got != "[Older](docs/combined.md#setup-1)\n[Later](/docs/combined.md#setup-2)\n[First](docs/combined.md#setup)\n" {
		t.Fatalf("inbound links: %q", got)
	}
	for _, name := range []string{"old/one.md", "old/two.md"} {
		if _, exists := out[name]; exists {
			t.Fatalf("%s was consumed; its bytes should not be written back", name)
		}
	}
}

func TestMergeDocsIntoNewFileWithoutFirstHeading(t *testing.T) {
	files := map[string][]byte{
		"one.md":    []byte("There is only a paragraph.\n"),
		"two.md":    []byte("# Second\n\n[First](one.md)\n"),
		"README.md": []byte("[First](one.md) [Second](two.md)\n"),
	}
	out, _, err := mergeDocs(files, []string{"one.md", "two.md"}, "docs/combined.md")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out["docs/combined.md"]); got != "There is only a paragraph.\n\n# Second\n\n[First](combined.md)\n" {
		t.Fatalf("combined document: %q", got)
	}
	if got := string(out["README.md"]); got != "[First](docs/combined.md) [Second](docs/combined.md#second)\n" {
		t.Fatalf("inbound links: %q", got)
	}
}

func TestRelocateRenumbersAnchorsInBothFiles(t *testing.T) {
	files := map[string][]byte{
		"README.md":      []byte("# Home\n\n[Stays](#commands-1)\n\n## Move\n\n[Out](#stay)\n[Child](#commands)\n![Icon](images/icon.png)\n\n### Commands\n\nMoved.\n\n## Stay\n\n### Commands\n\nUnchanged.\n"),
		"docs/guide.md":  []byte("---\ntitle: Guide\n---\n\n# Guide\n\n[First](#commands)\n\n## Commands\n"),
		"notes/trail.md": []byte("[Moved](../README.md#commands)\n[Kept](../README.md#commands-1)\n[Whole page](../README.md)\n"),
	}
	out, warnings, err := moveSection(files, "README.md", "move", "docs/guide.md")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("relocate: %v, %v", err, warnings)
	}
	if got := string(out["README.md"]); got != "# Home\n\n[Stays](#commands)\n\n## Stay\n\n### Commands\n\nUnchanged.\n" {
		t.Fatalf("remaining source: %q", got)
	}
	if got := string(out["docs/guide.md"]); got != "---\ntitle: Guide\n---\n\n# Guide\n\n[First](#commands)\n\n## Commands\n\n## Move\n\n[Out](../README.md#stay)\n[Child](#commands-1)\n![Icon](../images/icon.png)\n\n### Commands\n\nMoved.\n\n" {
		t.Fatalf("destination: %q", got)
	}
	if got := string(out["notes/trail.md"]); got != "[Moved](../docs/guide.md#commands-1)\n[Kept](../README.md#commands)\n[Whole page](../README.md)\n" {
		t.Fatalf("inbound links: %q", got)
	}
}

func TestStructuralChangesRefuseUnsafeMarkdown(t *testing.T) {
	for _, tc := range []struct {
		name, from, to, inbound, errorText string
	}{
		{"reference", "# Setup\n\n[Read][one]\n\n[one]: one.md\n", "# Main\n", "", "reference-style"},
		{"empty reference", "# Setup\n\n[one]: <>\n", "# Main\n", "", "reference-style"},
		{"front matter", "---\ntitle: Setup\n---\n\n# Setup\n", "# Main\n", "", "front matter"},
		{"HTML", "# Setup\n\n<img src=\"figure.png\">\n", "# Main\n", "", "HTML"},
		{"footnote", "# Setup\n\nText.[^1]\n", "# Main\n", "", "footnotes"},
		{"unclosed fence", "Just text.\n", "# Main\n\n~~~\n", "", "Markdown structure"},
		{"activated reference", "# Setup\n\n[Read][one]\n", "# Main\n\n[one]: one.md\n", "", "activate an existing link reference"},
		{"unresolved inbound", "# Setup\n", "# Main\n", "[Unknown](old.md#missing)\n", "unresolved heading"},
		{"custom id collision", "# Setup\n", "# Main\n\n<a name=\"setup\"></a>\n", "", "HTML anchor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string][]byte{"old.md": []byte(tc.from), "new.md": []byte(tc.to), "README.md": []byte(tc.inbound)}
			out, _, err := mergeDocs(files, []string{"old.md"}, "new.md")
			if err == nil || !strings.Contains(err.Error(), tc.errorText) || out != nil {
				t.Fatalf("expected %q refusal, got %v and %v", tc.errorText, err, out)
			}
		})
	}
}

package rewrite

import (
	"strings"
	"testing"
)

func TestAutolinkExactTitlesAndIdempotence(t *testing.T) {
	files := map[string][]byte{
		"docs/Install Notes.md": []byte("# Install Guide\n\n### First Run\n\nThe First Run follows setup.\n"),
		"docs/cli.md":           []byte("# Command Reference\n\n## Advanced Flags\n"),
		"notes/readme.md":       []byte("Read the Install Guide. The First Run is next. Install Guide again.\n\n- Advanced Flags are optional.\n"),
		"plain.md":              []byte("This text has no known title mentions.\n"),
	}
	edits := Autolink(files)
	want := "Read the [Install Guide](../docs/Install%20Notes.md). The [First Run](../docs/Install%20Notes.md#first-run) is next. Install Guide again.\n\n- [Advanced Flags](../docs/cli.md#advanced-flags) are optional.\n"
	if len(edits) != 1 || string(edits["notes/readme.md"]) != want {
		t.Fatalf("unexpected edits: %q", edits)
	}
	files["notes/readme.md"] = edits["notes/readme.md"]
	if second := Autolink(files); len(second) != 0 {
		t.Fatalf("second run should make no changes: %q", second)
	}
}

func TestAutolinkLeavesMarkdownStructureAlone(t *testing.T) {
	src := "---\ntitle: Install Guide\n---\n\n# Install Guide Overview\n\n" +
		"`Install Guide` and **Install Guide** and [Install Guide](other.md).\n\n" +
		"<!-- Install Guide -->\n\n" +
		"Read <span>Install Guide</span> before setup.\n\n" +
		"```md\nInstall Guide\n```\n\n" +
		"> Refer to the Install Guide.\n\n" +
		"Went to X-Install Guide, Install Guides, install guide and [Install Guide].\n\n" +
		"Read the Install Guide before setup.\n"
	files := map[string][]byte{
		"README.md":       []byte(src),
		"docs/install.md": []byte("# Install Guide\n"),
		"other.md":        []byte("# Other Guide\n"),
	}
	edits := Autolink(files)
	want := strings.Replace(src, "Read the Install Guide before setup.", "Read the [Install Guide](docs/install.md) before setup.", 1)
	if len(edits) != 1 || string(edits["README.md"]) != want {
		t.Fatalf("unexpected edits: %q\nwant: %q", edits, want)
	}
}

func TestAutolinkDoesNotGuessAmbiguousTitles(t *testing.T) {
	files := map[string][]byte{
		"README.md":  []byte("Try an Install Guide Extra or just a Setup. See Install Guide.\n"),
		"a.md":       []byte("# Install Guide\n\n### Install Guide Extra\n"),
		"b.md":       []byte("# Install Guide Extra\n"),
		"short.md":   []byte("# Setup\n"),
		"foreign.md": []byte("# Translation Notes\n\n## Ångström Guide\n"),
		"notes.md":   []byte("Try Ångström Guide.\n\nIt isn't XÅngström Guide.\n"),
	}
	edits := Autolink(files)
	if got := string(edits["README.md"]); got != "Try an Install Guide Extra or just a Setup. See [Install Guide](a.md).\n" {
		t.Fatalf("unexpected ambiguous edit: %q", got)
	}
	if got := string(edits["notes.md"]); got != "Try [Ångström Guide](foreign.md#%C3%A5ngstr%C3%B6m-guide).\n\nIt isn't XÅngström Guide.\n" {
		t.Fatalf("unexpected Unicode edit: %q", got)
	}
}

func TestAutolinkSkipsExistingReferenceLinksAndPageAnchors(t *testing.T) {
	files := map[string][]byte{
		"README.md":       []byte("[Steps][guide]. Later, see Install Guide and First Run again.\n\n[guide]: docs/install.md#install-guide\n\n[Run](docs/install.md#first-run)\n"),
		"docs/install.md": []byte("# Install Guide\n\n## First Run\n"),
	}
	if edits := Autolink(files); len(edits) != 0 {
		t.Fatalf("these destinations are already linked: %q", edits)
	}
}

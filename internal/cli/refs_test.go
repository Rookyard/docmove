package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rookyard/docmove/internal/rewrite"
)

func callRefsCLI(args ...string) (int, string, string) {
	var out, stderr bytes.Buffer
	status := run(args, &out, &stderr, rewrite.Extract)
	return status, out.String(), stderr.String()
}

func TestRefsListsIncomingLinks(t *testing.T) {
	root := t.TempDir()
	readme := "# Home\n" +
		"[Guide](docs/guide.md)\n" +
		"[Rooted](/docs/guide.md?mode=one#install)\n" +
		"[Reference][guide]\n\n" +
		"[guide]: <docs/guide.md#caf%C3%A9>\n\n" +
		"<a href='docs/guide.md#install'>HTML</a>\n\n" +
		"```md\n[Code](docs/guide.md#install)\n```\n\n" +
		"[Remote](https://example.org/docs/guide.md#install)\n"
	readmePath := put(t, root, "README.md", readme)
	put(t, root, "docs/guide.md", "# Guide\n\n[Self](#install)\n")
	put(t, root, "docs/other.md", "[Neighbor](guide.md#install)\n")
	put(t, root, "vendor/README.md", "[Skip](/docs/guide.md)\n")

	code, out, stderr := callRefsCLI("refs", "--root", root, "docs/guide.md")
	want := "README.md:2: \"docs/guide.md\"\n" +
		"README.md:3: \"/docs/guide.md?mode=one#install\"\n" +
		"README.md:6: \"docs/guide.md#caf%C3%A9\"\n" +
		"README.md:8: \"docs/guide.md#install\"\n" +
		"docs/guide.md:3: \"#install\"\n" +
		"docs/other.md:1: \"guide.md#install\"\n"
	if code != 0 || stderr != "" || out != want {
		t.Fatalf("refs: status %d, stdout %q, stderr %q", code, out, stderr)
	}
	code, out, stderr = callRefsCLI("refs", "--root", root, "docs/guide.md#install")
	want = "README.md:3: \"/docs/guide.md?mode=one#install\"\n" +
		"README.md:8: \"docs/guide.md#install\"\n" +
		"docs/guide.md:3: \"#install\"\n" +
		"docs/other.md:1: \"guide.md#install\"\n"
	if code != 0 || stderr != "" || out != want {
		t.Fatalf("refs by heading: status %d, stdout %q, stderr %q", code, out, stderr)
	}
	code, out, stderr = callRefsCLI("refs", "--root", root, "docs/guide.md#caf%C3%A9")
	if code != 0 || stderr != "" || out != "README.md:6: \"docs/guide.md#caf%C3%A9\"\n" {
		t.Fatalf("encoded heading: status %d, stdout %q, stderr %q", code, out, stderr)
	}
	assertFile(t, readmePath, readme)
}

func TestRefsSupportsMissingTargetsAndNoMatches(t *testing.T) {
	root := t.TempDir()
	put(t, root, "README.md", "[Stale](docs/old.md#start)\n")
	code, out, stderr := callRefsCLI("refs", "--root", root, "docs/old.md#start")
	if code != 0 || stderr != "" || out != "README.md:1: \"docs/old.md#start\"\n" {
		t.Fatalf("missing target: status %d, stdout %q, stderr %q", code, out, stderr)
	}
	code, out, stderr = callRefsCLI("refs", "--root", root, "unreferenced.md")
	if code != 0 || stderr != "" || !strings.Contains(out, "No incoming references") {
		t.Fatalf("no matches: status %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestRefsUsageAndInvalidRoot(t *testing.T) {
	for _, args := range [][]string{
		{"refs"}, {"refs", "one.md", "two.md"}, {"refs", "../outside.md"}, {"refs", "empty.md#"}, {"refs", "doc.md#%"}, {"refs", "--apply", "doc.md"},
	} {
		code, out, stderr := callRefsCLI(args...)
		if code != 2 || out != "" || !strings.Contains(stderr, refsUsage) {
			t.Errorf("args %v: status %d, stdout %q, stderr %q", args, code, out, stderr)
		}
	}
	code, out, stderr := callRefsCLI("refs", "--help")
	if code != 0 || out != refsUsage || stderr != "" {
		t.Fatalf("help: status %d, stdout %q, stderr %q", code, out, stderr)
	}
	code, out, stderr = callRefsCLI("refs", "--root", filepath.Join(t.TempDir(), "missing"), "doc.md")
	if code != 1 || out != "" || !strings.Contains(stderr, "open docs root") {
		t.Fatalf("bad root: status %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestRefsListsDirectoryAndDescendants(t *testing.T) {
	root := t.TempDir()
	put(t, root, "README.md", "[Folder](old/guides/)\n[Page](old/guides/start.md#install)\n[Image](old/guides/assets/map.svg)\n[Other](old/guides-archive/start.md)\n[Routed](/start/)\n")
	put(t, root, "routes.json", `{"/start/":"old/guides/start.md"}`)

	code, out, stderr := callRefsCLI("refs", "--root", root, "--routes", "routes.json", "./old/guides/")
	want := "README.md:1: \"old/guides/\"\n" +
		"README.md:2: \"old/guides/start.md#install\"\n" +
		"README.md:3: \"old/guides/assets/map.svg\"\n" +
		"README.md:5: \"/start/\"\n"
	if code != 0 || out != want || stderr != "" {
		t.Fatalf("refs: status %d, stdout %q, stderr %q", code, out, stderr)
	}

	code, out, stderr = callRefsCLI("refs", "--root", root, "./old/guides/start.md#install")
	if code != 0 || out != "README.md:2: \"old/guides/start.md#install\"\n" || stderr != "" {
		t.Fatalf("refs with shell-style path: status %d, stdout %q, stderr %q", code, out, stderr)
	}

	code, out, stderr = callRefsCLI("refs", "--root", root, "old/guides/#install")
	if code != 2 || out != "" || !strings.Contains(stderr, "a directory selector cannot have a heading") {
		t.Fatalf("refs with directory heading: status %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestRefsFailsWhenNoDocumentsWereScanned(t *testing.T) {
	code, out, stderr := callRefsCLI("refs", "--root", t.TempDir(), "target.md")
	if code != 1 || out != "" || !strings.Contains(stderr, "no documentation files scanned") {
		t.Fatalf("empty scan: status %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestOutgoingRefsReportsLocalAndUncheckedLinks(t *testing.T) {
	root := t.TempDir()
	readme := "# Home\n" +
		"[Install](guide.md#install) [Again](guide.md#install)\n" +
		"[Missing heading](guide.md#missing)\n" +
		"[Missing file](gone.md)\n" +
		"[Published](/guide/#install)\n" +
		"[MDX](details.mdx#generated) [Browser](guide.md#L12)\n" +
		"[Remote](https://example.org/) [Outside](../../outside.md)\n\n" +
		"<img src='../assets/map.svg'>\n\n" +
		"[Ref][guide]\n\n" +
		"[guide]: guide.md\n\n" +
		"```md\n[Example](gone.md)\n```\n"
	readmePath := put(t, root, "docs/README.md", readme)
	put(t, root, "docs/guide.md", "# Install\n")
	put(t, root, "docs/details.mdx", "# Details\n")
	put(t, root, "assets/map.svg", "<svg/>")
	put(t, root, "routes.json", `{"/guide/":"docs/guide.md"}`)
	code, out, stderr := callRefsCLI("refs", "--root", root, "--routes", "routes.json", "--outgoing", "./docs/README.md")
	want := `docs/README.md:2: "guide.md#install" -> "docs/guide.md#install" (heading found)
docs/README.md:2: "guide.md#install" -> "docs/guide.md#install" (heading found)
docs/README.md:3: "guide.md#missing" -> "docs/guide.md#missing" (missing heading)
docs/README.md:4: "gone.md" -> "docs/gone.md" (missing local path)
docs/README.md:5: "/guide/#install" -> "docs/guide.md#install" (heading found)
docs/README.md:6: "details.mdx#generated" -> "docs/details.mdx#generated" (local path found; fragment not checked)
docs/README.md:6: "guide.md#L12" -> "docs/guide.md" (local path found; fragment not checked)
docs/README.md:7: "https://example.org/" external; not checked
docs/README.md:7: "../../outside.md" unsupported target; not checked
docs/README.md:9: "../assets/map.svg" -> "assets/map.svg" (local path found)
docs/README.md:13: "guide.md" -> "docs/guide.md" (local path found)
`
	if code != 0 || out != want || stderr != "" {
		t.Fatalf("outgoing: status %d, stdout %q, stderr %q", code, out, stderr)
	}
	assertFile(t, readmePath, readme)
}

func TestOutgoingRefsRequiresOneExistingDocument(t *testing.T) {
	root := t.TempDir()
	put(t, root, "notes.md", "# Notes\n")
	put(t, root, "page.mdx", "[Notes](notes.md)\n\n<Component href='gone.md' />\n")
	for _, args := range [][]string{nil, {"notes.md", "page.mdx"}, {"notes.md#heading"}, {"docs/"}, {"file.html"}} {
		code, out, stderr := callRefsCLI(append([]string{"refs", "--root", root, "--outgoing"}, args...)...)
		if code != 2 || out != "" || !strings.Contains(stderr, refsUsage) {
			t.Errorf("args %v: status %d, stdout %q, stderr %q", args, code, out, stderr)
		}
	}
	code, out, stderr := callRefsCLI("refs", "--root", root, "--outgoing", "missing.md")
	if code != 1 || out != "" || !strings.Contains(stderr, "must be an existing regular file") {
		t.Fatalf("missing source: status %d, stdout %q, stderr %q", code, out, stderr)
	}
	code, out, stderr = callRefsCLI("refs", "--root", root, "--outgoing", "notes.md")
	if code != 0 || out != "No supported outgoing references found in \"notes.md\".\n" || stderr != "" {
		t.Fatalf("no links: status %d, stdout %q, stderr %q", code, out, stderr)
	}
	code, out, stderr = callRefsCLI("refs", "--root", root, "--outgoing", "page.mdx")
	if code != 0 || out != "page.mdx:1: \"notes.md\" -> \"notes.md\" (local path found)\nSome MDX content was not scanned.\n" || stderr != "" {
		t.Fatalf("MDX: status %d, stdout %q, stderr %q", code, out, stderr)
	}
}

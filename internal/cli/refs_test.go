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

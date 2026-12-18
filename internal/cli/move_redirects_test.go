package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rookyard/docmove/internal/rewrite"
)

func TestMoveRedirectMapPreviewAndCreate(t *testing.T) {
	root := t.TempDir()
	putMove(t, root, "docs/old/a b.md", "# A\n", 0o644)
	putMove(t, root, "docs/old/sub/b.markdown", "# B\n", 0o644)
	putMove(t, root, "docs/old/img.png", "binary", 0o644)
	dry, diagnostics, code := runRedirectMove(t, root, "docs/old", "docs/new", "meta/routes.json", "--dry-run")
	if code != 0 || diagnostics != "" || !strings.Contains(dry, "--- /dev/null\n+++ b/meta/routes.json") ||
		!strings.Contains(dry, `+  "docs/old/a b.md": "docs/new/a b.md",`) || strings.Contains(dry, "img.png") {
		t.Fatalf("unexpected preview (%d):\n%s\n%s", code, dry, diagnostics)
	}
	assertMoveMissing(t, root, "meta")
	assertMoveMissing(t, root, "docs/new")
	assertMoveFile(t, root, "docs/old/a b.md", "# A\n")

	out, diagnostics, code := runRedirectMove(t, root, "docs/old", "docs/new", "meta/routes.json", "--apply")
	if code != 0 || diagnostics != "" {
		t.Fatalf("unexpected apply (%d):\n%s\n%s", code, out, diagnostics)
	}
	assertMoveFile(t, root, "meta/routes.json", "{\n  \"docs/old/a b.md\": \"docs/new/a b.md\",\n  \"docs/old/sub/b.markdown\": \"docs/new/sub/b.markdown\"\n}\n")
	assertMoveMissing(t, root, "docs/old")
	assertMoveFile(t, root, "docs/new/a b.md", "# A\n")
	assertMoveFile(t, root, "docs/new/img.png", "binary")
}

func TestMoveRedirectMapMergesAffectedChains(t *testing.T) {
	root := t.TempDir()
	putMove(t, root, "middle.md", "# Middle\n", 0o644)
	putMove(t, root, "routes.json", `{"older.md":"old.md","old.md":"middle.md","other-a.md":"other-b.md","other-b.md":"other-c.md"}`, 0o640)
	out, errout, code := runRedirectMove(t, root, "middle.md", "new.md", "routes.json", "--apply")
	if code != 0 || errout != "" {
		t.Fatalf("unexpected result (%d):\n%s\n%s", code, out, errout)
	}
	want := "{\n  \"middle.md\": \"new.md\",\n  \"old.md\": \"new.md\",\n  \"older.md\": \"new.md\",\n  \"other-a.md\": \"other-b.md\",\n  \"other-b.md\": \"other-c.md\"\n}\n"
	assertMoveFile(t, root, "routes.json", want)
	assertMoveMode(t, root, "routes.json", 0o640)
}

func TestMoveRedirectMapRefusesConflictsWithoutWrites(t *testing.T) {
	cases := []struct{ name, manifest, diagnostic string }{
		{"duplicate", `{"old.md":"one.md","old.md":"two.md"}`, "duplicate redirect"},
		{"existing conflict", `{"old.md":"other.md"}`, "already points"},
		{"cycle", `{"new.md":"old.md"}`, "redirect cycle"},
		{"shadow", `{"new.md":"elsewhere.md"}`, "already a redirect source"},
		{"outside", `{"old.md":"../escape.md"}`, "root-relative Markdown paths"},
		{"trailing", `{}{}`, "unexpected text"},
		{"not JSON object", `[]`, "expected a JSON object"},
		{"nonstring", `{"old.md":true}`, "invalid destination"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			putMove(t, root, "old.md", "# Old\n", 0o644)
			putMove(t, root, "routes.json", tc.manifest, 0o644)
			out, errout, code := runRedirectMove(t, root, "old.md", "new.md", "routes.json", "--apply")
			if code == 0 || !strings.Contains(errout, tc.diagnostic) {
				t.Fatalf("expected %q, got (%d) %s\n%s", tc.diagnostic, code, out, errout)
			}
			assertMoveFile(t, root, "old.md", "# Old\n")
			assertMoveMissing(t, root, "new.md")
			assertMoveFile(t, root, "routes.json", tc.manifest)
		})
	}
}

func TestMoveRedirectRejectsOverlapSymlinkAndAssetOnly(t *testing.T) {
	root := t.TempDir()
	putMove(t, root, "docs/page.md", "# Page\n", 0o644)
	putMove(t, root, "docs/p.png", "example", 0o644)
	putMove(t, root, "existing.json", "{}", 0o644)
	tests := [][3]string{
		{"docs", "new-docs", "docs/redirects.json"},
		{"docs", "new-docs", "new-docs/redirects.json"},
		{"docs", "new-docs", "../redirects.json"},
		{"docs/p.png", "pic.png", "redirects.json"},
	}
	if err := os.Symlink("existing.json", filepath.Join(root, "link.json")); err == nil {
		tests = append(tests, [3]string{"docs", "new-docs", "link.json"})
	}
	for _, args := range tests {
		_, errout, code := runRedirectMove(t, root, args[0], args[1], args[2], "--apply")
		if code == 0 || errout == "" {
			t.Fatalf("%v was not rejected", args)
		}
	}
	assertMoveMissing(t, root, "new-docs")
	assertMoveMissing(t, root, "redirects.json")
	assertMoveFile(t, root, "docs/page.md", "# Page\n")
	assertMoveFile(t, root, "existing.json", "{}")
}

func runRedirectMove(t *testing.T, root, from, to, manifest, flag string) (string, string, int) {
	t.Helper()
	var out, errout bytes.Buffer
	code := run([]string{"move", "--root", root, from, "--redirects", manifest, to, flag}, &out, &errout, rewrite.Extract)
	return out.String(), errout.String(), code
}

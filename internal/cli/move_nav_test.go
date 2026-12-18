package cli

import (
	"strings"
	"testing"
)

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

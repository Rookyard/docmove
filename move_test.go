package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMoveFilePreviewAndApply(t *testing.T) {
	root := t.TempDir()
	old := "docs/a/guide.md"
	next := "docs/manual/pages/renamed.md"
	guide := "# Guide\n\n![logo](../assets/a%20b.png) [same](#guide) [self](guide.md#guide)\n"
	index := "[Read](a/guide.md?x=1&amp;y=2#guide) [old reference]\n\n[old reference]: <a/guide.md#guide> \"title\"\n\n[rooted](/docs/a/guide.md?tab=one#guide) [remote](https://example.test/a/guide.md)\n"
	putMove(t, root, old, guide, 0o640)
	putMove(t, root, "docs/index.md", index, 0o644)
	putMove(t, root, "docs/assets/a b.png", "contents", 0o644)

	out, errout, status := callMove(root, old, next, "--dry-run")
	if status != 0 || errout != "" || !strings.Contains(out, "manual/pages/renamed.md?x=1&amp;y=2#guide") ||
		!strings.Contains(out, "../../assets/a%20b.png") {
		t.Fatalf("unexpected preview (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveFile(t, root, old, guide)
	assertMoveFile(t, root, "docs/index.md", index)
	assertMoveMissing(t, root, next)

	out, errout, status = callMove(root, old, next, "--apply")
	if status != 0 || errout != "" || !strings.Contains(out, "updated 2 file(s)") {
		t.Fatalf("unexpected result (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveMissing(t, root, old)
	assertMoveFile(t, root, next, "# Guide\n\n![logo](../../assets/a%20b.png) [same](#guide) [self](renamed.md#guide)\n")
	want := strings.ReplaceAll(index, "(a/guide.md", "(manual/pages/renamed.md")
	want = strings.ReplaceAll(want, "<a/guide.md", "<manual/pages/renamed.md")
	want = strings.ReplaceAll(want, "(/docs/a/guide.md?tab=one#guide)", "(/docs/manual/pages/renamed.md?tab=one#guide)")
	assertMoveFile(t, root, "docs/index.md", want)
	assertMoveMode(t, root, next, 0o640)
}

func TestMoveFolderKeepsAssetsAndRepairsLinks(t *testing.T) {
	root := t.TempDir()
	putMove(t, root, "README.md", "![badge](docs/topic/p.png) [topic](docs/topic/)\n", 0o644)
	putMove(t, root, "docs/index.md", "# Index\n", 0o644)
	putMove(t, root, "docs/topic/guide.md", "[index](../index.md) ![pic](p.png)\n", 0o644)
	putMove(t, root, "docs/topic/p.png", "a\x00b\xff", 0o600)
	putMove(t, root, "docs/topic/sub/topic.md", "[guide](../guide.md)\n", 0o644)
	if err := os.Mkdir(filepath.Join(root, "docs/topic/empty"), 0o750); err != nil {
		t.Fatal(err)
	}
	out, errout, status := callMove(root, "docs/topic", "manual/parts/topic", "--apply")
	if status != 0 {
		t.Fatalf("unexpected result (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveMissing(t, root, "docs/topic")
	assertMoveFile(t, root, "manual/parts/topic/p.png", "a\x00b\xff")
	assertMoveMode(t, root, "manual/parts/topic/p.png", 0o600)
	assertMoveMode(t, root, "manual/parts/topic/empty", 0o750)
	assertMoveFile(t, root, "manual/parts/topic/sub/topic.md", "[guide](../guide.md)\n")
	assertMoveFile(t, root, "manual/parts/topic/guide.md", "[index](../../../docs/index.md) ![pic](p.png)\n")
	assertMoveFile(t, root, "README.md", "![badge](manual/parts/topic/p.png) [topic](manual/parts/topic/)\n")
}

func TestMoveUpdatesMkDocsNavAlongsideMarkdown(t *testing.T) {
	root := t.TempDir()
	cfg := "# Keep this comment.\nsite_name: Sample\nnav:\n  - Intro: guide/intro.md # home\n  - External: https://example.test/guide/intro.md\n"
	want := strings.Replace(cfg, "Intro: guide/intro.md", "Intro: manual/start.md", 1)
	putMove(t, root, "mkdocs.yml", cfg, 0o640)
	putMove(t, root, "docs/guide/intro.md", "# Intro\n", 0o644)
	putMove(t, root, "docs/index.md", "[Start](guide/intro.md#intro)\n", 0o644)

	out, errout, status := callMove(root, "docs/guide/intro.md", "docs/manual/start.md", "--dry-run")
	if status != 0 || !strings.Contains(out, "+  - Intro: manual/start.md # home") {
		t.Fatalf("unexpected preview (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveFile(t, root, "mkdocs.yml", cfg)
	out, errout, status = callMove(root, "docs/guide/intro.md", "docs/manual/start.md", "--apply")
	if status != 0 {
		t.Fatalf("unexpected result (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveFile(t, root, "mkdocs.yml", want)
	assertMoveFile(t, root, "docs/index.md", "[Start](manual/start.md#intro)\n")
	assertMoveMode(t, root, "mkdocs.yml", 0o640)
}

func TestMoveRejectsExistingUnsafeAndSymlinkPaths(t *testing.T) {
	root := t.TempDir()
	putMove(t, root, "docs/topic/guide.md", "# Guide\n", 0o644)
	putMove(t, root, "existing.md", "# Leave me\n", 0o644)
	tests := [][2]string{{"docs/topic", "docs/topic/new"}, {"docs/topic/guide.md", "existing.md"}, {"docs/topic", "../outside"}}
	if err := os.Symlink("docs/topic", filepath.Join(root, "shortcut")); err == nil {
		tests = append(tests, [2]string{"shortcut", "new"}, [2]string{"docs/topic/guide.md", "shortcut/new.md"})
	}
	if err := os.Symlink("guide.md", filepath.Join(root, "docs/topic/shortcut.md")); err == nil {
		tests = append(tests, [2]string{"docs/topic", "new-docs"})
	}
	for _, paths := range tests {
		out, errout, status := callMove(root, paths[0], paths[1], "--apply")
		if status == 0 || errout == "" {
			t.Fatalf("%v: expected refusal, got (%d) %s\n%s", paths, status, out, errout)
		}
	}
	assertMoveFile(t, root, "docs/topic/guide.md", "# Guide\n")
	assertMoveFile(t, root, "existing.md", "# Leave me\n")
	assertMoveMissing(t, root, "new-docs")
}

func TestMoveRefusesMDX(t *testing.T) {
	root := t.TempDir()
	putMove(t, root, "guide/index.md", "# Guide\n", 0o644)
	putMove(t, root, "guide/deep/page.MDX", "# MDX\n", 0o644)
	putMove(t, root, "guide/deep/readme.txt", "asset\n", 0o644)
	for _, pair := range [][2]string{
		{"guide/deep/page.MDX", "out/page.mdx"},
		{"guide", "out/guide"},
		{"guide/deep/readme.txt", "out/page.mdx"},
	} {
		for _, flag := range []string{"--dry-run", "--apply"} {
			out, errout, status := callMove(root, pair[0], pair[1], flag)
			if status == 0 || out != "" || !strings.Contains(errout, "Docmove does not check or rewrite MDX links") {
				t.Fatalf("move %q to %q %s: unexpected result (%d) %q %q", pair[0], pair[1], flag, status, out, errout)
			}
			assertMoveMissing(t, root, "out")
			assertMoveFile(t, root, "guide/deep/page.MDX", "# MDX\n")
			assertMoveFile(t, root, "guide/deep/readme.txt", "asset\n")
			assertMoveFile(t, root, "guide/index.md", "# Guide\n")
		}
	}
}

func TestMoveLeavesUnrelatedLinkSpellingAlone(t *testing.T) {
	root := t.TempDir()
	putMove(t, root, "index.md", "[moving](docs/guide.md#guide)\n", 0o644)
	putMove(t, root, "docs/guide.md", "# Guide\n", 0o644)
	unrelated := "[same page](../nested/page.md#page)\n\n# Page\n"
	putMove(t, root, "nested/page.md", unrelated, 0o644)
	out, errout, status := callMove(root, "docs/guide.md", "handbook/guide.md", "--dry-run")
	if status != 0 || errout != "" || strings.Contains(out, "nested/page.md") {
		t.Fatalf("unexpected preview (%d):\n%s\n%s", status, out, errout)
	}
	out, errout, status = callMove(root, "docs/guide.md", "handbook/guide.md", "--apply")
	if status != 0 || errout != "" {
		t.Fatalf("unexpected apply (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveFile(t, root, "nested/page.md", unrelated)
	assertMoveFile(t, root, "index.md", "[moving](handbook/guide.md#guide)\n")
}

func callMove(root, from, to, flag string) (string, string, int) {
	var out, errout bytes.Buffer
	status := runMove([]string{"--root", root, from, to, flag}, &out, &errout)
	return out.String(), errout.String(), status
}

func putMove(t *testing.T, root, name, contents string, mode fs.FileMode) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
}

func assertMoveFile(t *testing.T, root, name, want string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil || string(data) != want {
		t.Fatalf("%s: read %q, %v; want %q", name, data, err, want)
	}
}

func assertMoveMode(t *testing.T, root, name string, mode fs.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != mode {
		t.Fatalf("%s: mode is %04o, want %04o", name, info.Mode().Perm(), mode)
	}
}

func assertMoveMissing(t *testing.T, root, name string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); !os.IsNotExist(err) {
		t.Fatalf("%s: expected missing, got %v", name, err)
	}
}

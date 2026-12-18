package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMoveRootedLinksStayValid(t *testing.T) {
	root := t.TempDir()
	put(t, root, "README.md", "[start](/docs/start.md#start) [old](/known-missing.md)\n")
	put(t, root, "docs/start.md", "# Start\n\n[home](/README.md)\n")
	var out, errOut bytes.Buffer
	check := func() {
		t.Helper()
		out.Reset()
		errOut.Reset()
		if code := runCheck([]string{"--root", root}, &out, &errOut); code != 1 ||
			!strings.Contains(out.String(), "/known-missing.md") || strings.Count(out.String(), "broken link") != 1 {
			t.Fatalf("check: %d, %s %s", code, out.String(), errOut.String())
		}
	}
	check()
	preview, stderr, code := callMove(root, "docs/start.md", "guide/new start.md", "--dry-run")
	if code != 0 || !strings.Contains(preview, "Rename ") || !strings.Contains(preview, "/guide/new%20start.md#start") ||
		!strings.Contains(preview, "no new problems in supported local links") || strings.Contains(preview, "missing path") {
		t.Fatalf("preview: %d, %s %s", code, preview, stderr)
	}
	assertMoveMissing(t, root, "guide/new start.md")
	if out, err, code := callMove(root, "docs/start.md", "guide/new start.md", "--apply"); code != 0 {
		t.Fatalf("apply: %d, %s %s", code, out, err)
	}
	assertMoveFile(t, root, "guide/new start.md", "# Start\n\n[home](/README.md)\n")
	assertMoveFile(t, root, "README.md", "[start](/guide/new%20start.md#start) [old](/known-missing.md)\n")
	check()
}

func TestPreviewReportsNewBreakageAndApplyWritesNothing(t *testing.T) {
	root := t.TempDir()
	original := "# Guide\n\n## Install\n\n<span id=\"custom\"></span>\n"
	link := "# Index\n\n[Install details](/README.md#custom)\n"
	put(t, root, "README.md", original)
	put(t, root, "docs/index.md", link)
	var out, errOut bytes.Buffer
	if code := runCheck([]string{"--root", root}, &out, &errOut); code != 0 {
		t.Fatalf("baseline check: %d, %s %s", code, out.String(), errOut.String())
	}
	args := []string{"README.md#install", "docs/install.md"}
	for _, flags := range [][]string{args, append(args, "--apply")} {
		code, output, stderr := runStructureCLI(root, "extract", flags...)
		if code != 1 || !strings.Contains(output, "docs/index.md:3: broken link") ||
			!strings.Contains(stderr, "no files were changed") {
			t.Fatalf("extract %v: %d, %s %s", flags, code, output, stderr)
		}
		if len(flags) == len(args) && (!strings.Contains(output, `Create "docs/install.md"`) ||
			!strings.Contains(output, "backup") || !strings.Contains(output, "+++ b/docs/install.md")) {
			t.Fatalf("preview omitted summary, recovery note, or diff:\n%s", output)
		}
		assertMoveFile(t, root, "README.md", original)
		assertMoveFile(t, root, "docs/index.md", link)
		assertMoveMissing(t, root, "docs/install.md")
	}
}

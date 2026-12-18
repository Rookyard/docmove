package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func callCheck(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := runCheck(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestCheckLocalLinks(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "README.md", "# Home\n\n[Setup](docs/guide.md#setup)\n[Logo](images/logo%20mark.svg)\n"+
		"[Broken document](docs/missing.md)\n[Broken heading](docs/guide.md#no-such-anchor)\n"+
		"![Missing image](images/missing.svg)\n[Missing fragment](#absent)\n"+
		"[Remote](https://example.test/no-file#no-anchor)\n[Protocol-relative](//example.test/no-file)\n"+
		"[Raw HTML anchor](docs/guide.md#custom)\n[Root-relative](/docs/guide.md#setup)\n"+
		"[Directory](docs/)\n[Text fragment](docs/guide.md#:~:text=Setup)\n[Line anchor](docs/guide.md#L4-L9)\n"+
		"[Case matters](docs/guide.md#SETUP)\n[Path isn't a directory](docs/guide.md/)\n"+
		"[Image fragment](images/logo%20mark.svg#part)\n[Resolved reference][guide]\n\n[guide]: docs/guide.md#setup\n"+
		"\n```md\n[Example](not-real.md)\n```\n\nA footnote.[^1]\n\n[^1]: Example\n")
	put(t, dir, "docs/guide.md", "# Setup\n\n<a name=\"custom\"></a>\n\n[Guide](../README.md#home)\n"+
		"[Unknown][missing]\n\n[missing]: nowhere.md\n")
	put(t, dir, "images/logo mark.svg", "<svg/>")
	put(t, dir, "vendor/README.md", "[Skipped](missing.md)\n")
	put(t, dir, ".hidden.md", "[Skipped](missing.md)\n")

	code, stdout, stderr := callCheck("--root", dir)
	if code != 1 || stderr != "" {
		t.Fatalf("check: %d, stderr %q", code, stderr)
	}
	want := strings.Join([]string{
		"Checked 2 Markdown files: 7 broken local links, 0 unverifiable links.",
		"",
		"Broken local links:",
		`README.md:5: broken link "docs/missing.md" (missing path docs/missing.md)`,
		`README.md:6: broken link "docs/guide.md#no-such-anchor" (missing heading #no-such-anchor in docs/guide.md)`,
		`README.md:7: broken link "images/missing.svg" (missing path images/missing.svg)`,
		`README.md:8: broken link "#absent" (missing heading #absent in README.md)`,
		`README.md:16: broken link "docs/guide.md#SETUP" (missing heading #SETUP in docs/guide.md)`,
		`README.md:17: broken link "docs/guide.md/" (missing path docs/guide.md)`,
		`docs/guide.md:8: broken link "nowhere.md" (missing path docs/nowhere.md)`,
		"",
	}, "\n")
	if stdout != want {
		t.Fatalf("diagnostics:\n%s\nwant:\n%s", stdout, want)
	}
}

func TestCheckCleanAndUsage(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "README.md", "# Guide\r\n\r\n"+
		"[Same](#guide)\r\n[Other](docs/README.markdown#caf%C3%A9)\r\n"+
		"[Repeated](docs/README.markdown#café-1)\r\n[Outside scope](../README.md#unknown)\r\n"+
		"[Escaped path](docs/salt%23pepper.md?flag=1&copy=true#details)\r\n")
	put(t, dir, "docs/README.markdown", "# Café\n\n## Café\n")
	put(t, dir, "docs/salt#pepper.md", "# Details\n")
	code, stdout, stderr := callCheck("--root=" + dir)
	if code != 0 || stdout != "Checked 3 Markdown files: 0 broken local links, 0 unverifiable links.\n" || stderr != "" {
		t.Fatalf("clean check: %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	for _, flags := range [][]string{{"--apply"}, {"something.md"}, {"--root"}, {"--root="}} {
		if code, stdout, stderr := callCheck(flags...); code != 2 || stdout != "" || !strings.Contains(stderr, checkUsage) {
			t.Errorf("usage for %q: code %d, stdout %q, stderr %q", flags, code, stdout, stderr)
		}
	}
	if code, stdout, stderr := callCheck("--help"); code != 0 || stdout != checkUsage || stderr != "" {
		t.Fatalf("help: %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestCheckDoesNotFollowSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	put(t, dir, "README.md", "[Other](elsewhere/README.md#no-such-heading)\n")
	put(t, outside, "README.md", "## Home\n")
	if err := os.Symlink(outside, filepath.Join(dir, "elsewhere")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	code, stdout, stderr := callCheck("--root", dir)
	if code != 0 || stdout != "Checked 1 Markdown file: 0 broken local links, 0 unverifiable links.\n" || stderr != "" {
		t.Fatalf("check: %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, _, stderr = callCheck("--root", filepath.Join(dir, "elsewhere"))
	if code != 1 || !strings.Contains(stderr, "refusing symlink") {
		t.Fatalf("symlink root: %d, stderr %q", code, stderr)
	}
}

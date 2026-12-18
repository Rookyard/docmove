package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestMDXMoveRewritesOnlySupportedIncomingLinks(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "setup.md", "# Setup\n")
	prefix := "---\ntitle: Example\n---\nimport Note from './note.js';\n\n"
	untouched := "\n```mdx\n[fenced](setup.md)\n```\n\n<Note href={`setup.md`}>\n[unknown](setup.md)\n</Note>\n"
	page := prefix + "[Setup](setup.md#setup)\n" + untouched
	put(t, dir, "index.mdx", page)

	var out, stderr bytes.Buffer
	status := runRefs([]string{"--root", dir, "setup.md#setup"}, &out, &stderr)
	if status != 0 || out.String() != "index.mdx:6: \"setup.md#setup\"\n" {
		t.Fatalf("refs: %d, %q, %q", status, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	status = runMove([]string{"--root", dir, "setup.md", "guides/setup.md"}, &out, &stderr)
	if status != 0 || !strings.Contains(out.String(), "Only supported Markdown links in MDX") || !strings.Contains(out.String(), "+[Setup](guides/setup.md#setup)") {
		t.Fatalf("preview: %d, %q, %q", status, out.String(), stderr.String())
	}
	assertMoveFile(t, dir, "index.mdx", page)
	_, stderrText, status := callMove(dir, "setup.md", "guides/setup.md", "--apply")
	if status != 0 {
		t.Fatalf("apply: %d, %q", status, stderrText)
	}
	assertMoveFile(t, dir, "index.mdx", prefix+"[Setup](guides/setup.md#setup)\n"+untouched)
}

func TestMDXCheckDistinguishesStaticAndPartialCoverage(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "setup.md", "# Setup\n")
	put(t, dir, "example.mdx", "import Note from './note.js';\n\n[Setup](setup.md) and `<inline>{s}</inline>`\n")
	code, out, stderr := callCheck("--root", dir, "--format=json")
	if code != 0 || out != "{\"checked_files\":2,\"findings\":[]}\n" || stderr != "" {
		t.Fatalf("static: %d, %q, %q", code, out, stderr)
	}
	put(t, dir, "example.mdx", "[Missing](nowhere.md)\n\n{() => `[fake](bad.md)`}\n")
	code, out, stderr = callCheck("--root", dir)
	if code != 1 || !strings.Contains(out, "example.mdx:1:") || strings.Contains(out, "bad.md") || !strings.Contains(stderr, "1 MDX file(s) were only partially checked") {
		t.Fatalf("partial: %d, %q, %q", code, out, stderr)
	}
}

func TestChangedCheckBaselinesMDXLinks(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "example.mdx", "[Old](old.md)\n")
	commitCheckFixture(t, dir, "Baseline")
	put(t, dir, "example.mdx", "[Old](old.md)\n[New](new.md)\n")
	code, out, stderr := callCheck("--root", dir, "--changed", "--base", "HEAD")
	if code != 1 || !strings.Contains(out, "1 new broken local link, 1 existing broken local link") || !strings.Contains(out, "example.mdx:2:") || stderr != "" {
		t.Fatalf("changed: %d, %q, %q", code, out, stderr)
	}
}

func TestAllowPartialMDXOnlyWaivesIncompleteSourceCoverage(t *testing.T) {
	const warning = "1 MDX file(s) were only partially checked"
	for _, tt := range []struct {
		name, source, diagnostic string
		wantCode                 int
	}{
		{"partial", "[Guide](guide.md)\n\n<Widget />\n", warning, 0},
		{"broken link", "[Missing](missing.md)\n\n<Widget />\n", warning, 1},
		{"unverified fragment", "[Heading](guide.mdx#guide)\n\n<Widget />\n", "MDX target fragment(s) were not checked", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			put(t, dir, "example.mdx", tt.source)
			put(t, dir, "guide.md", "# Guide\n")
			put(t, dir, "guide.mdx", "# Guide\n")
			code, out, stderr := callCheck("--root", dir, "--allow-partial-mdx", "--format=json")
			if code != tt.wantCode || !strings.Contains(stderr, tt.diagnostic) ||
				!strings.Contains(out, "\"checked_files\":3") {
				t.Fatalf("code %d, stdout %q, stderr %q", code, out, stderr)
			}
		})
	}

	code, out, stderr := callCheck("--root", t.TempDir(), "--allow-partial-mdx")
	if code != 1 || !strings.Contains(stderr, "no Markdown files found") {
		t.Fatalf("empty scan: %d, %q, %q", code, out, stderr)
	}
}

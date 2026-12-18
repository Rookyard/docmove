package cli

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"
)

func TestCheckTextBuckets(t *testing.T) {
	broken := checkFinding{source: "notes.md", line: 4, raw: "missing.md", target: "missing.md", missingPath: true}
	unknown := checkFinding{source: "README.md", line: 2, raw: "private.md", err: fs.ErrPermission}
	existing := checkFinding{source: "old.md", line: 8, raw: "gone.md", target: "gone.md", missingPath: true}
	var out bytes.Buffer
	if err := writeCheckText(&out, 3, "main", []checkFinding{unknown, broken, existing}, []checkFinding{unknown, broken}, false, 0); err != nil {
		t.Fatal(err)
	}
	want := `Checked 3 Markdown files against the merge base with "main": 1 new broken local link, 1 existing broken local link, 1 unverifiable link.` +
		"\n\nNew broken local links:\n" + broken.String() + "\n\nUnverifiable links:\n" + unknown.String() + "\n"
	if out.String() != want {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
}

func TestCheckSummaryCLI(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "[Existing](missing.md)\n")
	commitCheckFixture(t, dir, "Baseline")
	put(t, dir, "README.md", "[Existing](missing.md)\n[New](gone.md)\n")
	code, out, stderr := callCheck("--root", dir, "--changed", "--base", "HEAD", "--summary")
	want := `Checked 1 Markdown file against the merge base with "HEAD": 1 new broken local link, 1 existing broken local link, 0 unverifiable links.` + "\n"
	if code != 1 || out != want || stderr != "" {
		t.Fatalf("summary: %d, stdout %q, stderr %q", code, out, stderr)
	}
	if code, out, stderr := callCheck("--summary", "--format=json"); code != 2 || out != "" || !strings.Contains(stderr, "requires text output") {
		t.Fatalf("summary and JSON: %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestCheckSummaryFailsWhenNoMarkdownIsScanned(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "index.txt", "[Not checked](gone.md)\n")
	code, out, stderr := callCheck("--root", dir, "--summary")
	if code != 1 || out != "No Markdown files checked.\n" || !strings.Contains(stderr, "no Markdown files found") {
		t.Fatalf("summary: %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestCheckChangedFailsWhenNoMarkdownRemains(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "# Home\n")
	commitCheckFixture(t, dir, "Baseline")
	testCheckGit(t, dir, "mv", "README.md", "README.txt")
	code, out, stderr := callCheck("--root", dir, "--changed", "--base", "HEAD")
	if code != 1 || out != "No Markdown files checked.\n" || !strings.Contains(stderr, "no Markdown files found") {
		t.Fatalf("changed: %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestCheckTextLimitPerGroup(t *testing.T) {
	findings := []checkFinding{
		{source: "guide.md", line: 1, raw: "gone.md", target: "gone.md", missingPath: true},
		{source: "guide.md", line: 2, raw: "missing.md", target: "missing.md", missingPath: true},
		{source: "guide.md", line: 3, raw: "private.md", err: fs.ErrPermission},
		{source: "guide.md", line: 4, raw: "other.md", err: fs.ErrPermission},
	}
	var out bytes.Buffer
	if err := writeCheckText(&out, 1, "", findings, findings, false, 1); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "2 broken local links, 2 unverifiable links") ||
		!strings.Contains(got, "gone.md") || !strings.Contains(got, "private.md") ||
		strings.Contains(got, "missing.md") || strings.Contains(got, "other.md") ||
		strings.Count(got, "1 more not shown") != 2 {
		t.Fatalf("unexpected limited output: %q", got)
	}
}

func TestCheckLimitCLI(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "README.md", "[First](one.md)\n[Second](two.md)\n")
	code, out, stderr := callCheck("--root", dir, "--limit", "1")
	if code != 1 || stderr != "" || !strings.Contains(out, "2 broken local links") ||
		!strings.Contains(out, "one.md") || strings.Contains(out, "two.md") {
		t.Fatalf("limit: %d, stdout %q, stderr %q", code, out, stderr)
	}
	for _, args := range [][]string{{"--limit=-1"}, {"--limit=1", "--summary"}, {"--limit=1", "--format=json"}} {
		if code, out, stderr := callCheck(args...); code != 2 || out != "" || !strings.Contains(stderr, "--limit") {
			t.Fatalf("%v: %d, stdout %q, stderr %q", args, code, out, stderr)
		}
	}
}

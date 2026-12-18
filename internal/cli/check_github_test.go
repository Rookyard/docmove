package cli

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckGitHubAnnotationsFromNarrowRoot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GITHUB_WORKSPACE", dir)
	put(t, dir, "docs/guide,100%.md", "# Guide\r\n\r\n[Missing](not%20here.md)\r\n")
	code, out, stderr := callCheck("--root", filepath.Join(dir, "docs"), "--format", "github")
	want := "Checked 1 Markdown file: 1 broken local link, 0 unverifiable links.\n" +
		"::error file=docs/guide%2C100%25.md,line=3,title=Broken documentation link::guide,100%25.md:3: broken link \"not%2520here.md\" (missing path not here.md)\n"
	if code != 1 || out != want || stderr != "" {
		t.Fatalf("status %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestCheckGitHubOnlyAnnotatesNewBreakage(t *testing.T) {
	dir := checkGitFixture(t)
	t.Setenv("GITHUB_WORKSPACE", dir)
	put(t, dir, "guide.md", "[Old](old.md)\n")
	commitCheckFixture(t, dir, "Baseline")
	args := []string{"--root", dir, "--changed", "--base", "HEAD", "--format=github"}
	code, out, stderr := callCheck(args...)
	if code != 0 || strings.Contains(out, "::error") || stderr != "" {
		t.Fatalf("clean status %d, stdout %q, stderr %q", code, out, stderr)
	}
	put(t, dir, "guide.md", "[Old](old.md)\n[New](new.md)\n")
	code, out, stderr = callCheck(args...)
	if code != 1 || !strings.Contains(out, "1 new broken local link, 1 existing broken local link") ||
		strings.Count(out, "::error") != 1 || !strings.Contains(out, "file=guide.md,line=2,") ||
		strings.Contains(out, "old.md") || stderr != "" {
		t.Fatalf("changed status %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestCheckGitHubEscapesWorkflowCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GITHUB_WORKSPACE", dir)
	finding := checkFinding{
		source: "x,%.md", line: 2, raw: "guide.md",
		err: errors.New("failure\r\n::stop-commands::not-a-command"),
	}
	var out bytes.Buffer
	if err := writeCheckGitHub(&out, dir, 1, "", []checkFinding{finding}, []checkFinding{finding}); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\n") != 2 || !strings.Contains(out.String(), "file=x%2C%25.md,line=2,title=Unverifiable documentation link::") ||
		!strings.Contains(out.String(), "failure%0D%0A::stop-commands::not-a-command") {
		t.Fatalf("unsafe or missing annotation: %q", out.String())
	}
}

func TestGitHubAnnotationPropertyEscapesColon(t *testing.T) {
	if got := githubAnnotationProperty.Replace("x:y"); got != "x%3Ay" {
		t.Fatalf("property = %q, want x%%3Ay", got)
	}
}

func TestCheckGitHubCapsAnnotationsWithoutChangingExit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GITHUB_WORKSPACE", dir)
	var source strings.Builder
	for i := range githubAnnotationLimit + 2 {
		fmt.Fprintf(&source, "[Missing](page-%d.md)\n", i)
	}
	put(t, dir, "guide.md", source.String())
	code, out, stderr := callCheck("--root", dir, "--format=github")
	if code != 1 || strings.Count(out, "::error") != githubAnnotationLimit ||
		!strings.Contains(out, "Annotated 50 of 52 findings.") || stderr != "" {
		t.Fatalf("status %d, stderr %q, stdout %q", code, stderr, out)
	}
}

func TestGitHubPlainOutputDoesNotBecomeAWorkflowCommand(t *testing.T) {
	var out bytes.Buffer
	_, err := fmt.Fprintln(githubPlainOutput{&out}, "docmove: failure ##[add-mask]value\r\n::stop-commands::not-a-command")
	want := `docmove: failure ##\x5badd-mask]value\r\n::stop-commands::not-a-command` + "\n"
	if err != nil || out.String() != want {
		t.Fatalf("stdout %q, error %v", out.String(), err)
	}
}

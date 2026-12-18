package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func checkGitFixture(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is unavailable")
	}
	dir := t.TempDir()
	testCheckGit(t, dir, "init", "-b", "main")
	return dir
}

func testCheckGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	gitArgs := append([]string{"-C", dir, "-c", "user.name=Docmove Test", "-c", "user.email=test@example.invalid",
		"-c", "commit.gpgSign=false", "-c", "core.hooksPath=" + filepath.Join(dir, "disabled-hooks")}, args...)
	cmd := exec.Command("git", gitArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commitCheckFixture(t *testing.T, dir, message string) {
	t.Helper()
	testCheckGit(t, dir, "add", ".")
	testCheckGit(t, dir, "commit", "-m", message)
}

func TestCheckChangedReportsNewRegressions(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "# Home\n\n[Guide](docs/guide.md#setup)\n![Logo](assets/logo.svg)\n")
	put(t, dir, "docs/guide.md", "# Setup\n")
	put(t, dir, "assets/logo.svg", "<svg/>")
	put(t, dir, "notes.md", "[Known bad link](already-missing.md)\n")
	commitCheckFixture(t, dir, "Initial docs")
	testCheckGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")

	testCheckGit(t, dir, "checkout", "-b", "feature")
	put(t, dir, "docs/guide.md", "# Getting started\n")
	if err := os.Remove(filepath.Join(dir, "assets", "logo.svg")); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "notes.md", "New introduction.\n\n[New duplicate](./already-missing.md)\n\n[Known bad link](already-missing.md)\n")
	commitCheckFixture(t, dir, "Update docs")
	newPage := put(t, dir, "new.md", "[Untracked page](not-created.md)\n")

	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), ".git"))
	code, stdout, stderr := callCheck("--root", dir, "--changed")
	if code != 1 || stderr != "" {
		t.Fatalf("check: %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	want := strings.Join([]string{
		`Checked 4 Markdown files against the merge base with "origin/main": 4 new broken local links, 1 existing broken local link, 0 unverifiable links.`,
		"",
		"New broken local links:",
		`README.md:3: broken link "docs/guide.md#setup" (missing heading #setup in docs/guide.md)`,
		`README.md:4: broken link "assets/logo.svg" (missing path assets/logo.svg)`,
		`new.md:1: broken link "not-created.md" (missing path not-created.md)`,
		`notes.md:3: broken link "./already-missing.md" (missing path already-missing.md)`,
		"",
	}, "\n")
	if stdout != want {
		t.Fatalf("diagnostics:\n%s\nwant:\n%s", stdout, want)
	}
	assertFile(t, newPage, "[Untracked page](not-created.md)\n")
}

func TestCheckChangedUsesMergeBase(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "# Home\n\n[Known bad link](already-missing.md)\n")
	commitCheckFixture(t, dir, "Initial docs")
	testCheckGit(t, dir, "branch", "feature")

	put(t, dir, "already-missing.md", "# New page on main\n")
	commitCheckFixture(t, dir, "Fix preexisting main link")
	testCheckGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	testCheckGit(t, dir, "checkout", "feature")
	put(t, dir, "README.md", "# Home\n\nIntro changed on the PR.\n\n[Link still broken](already-missing.md)\n")
	commitCheckFixture(t, dir, "Edit the introduction")

	code, stdout, stderr := callCheck("--root", dir, "--changed")
	if code != 0 || !strings.Contains(stdout, "0 new broken local links, 1 existing broken local link") || stderr != "" {
		t.Fatalf("merge base comparison: %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	put(t, dir, "notes.md", "[New broken link](new-missing.md)\n")
	commitCheckFixture(t, dir, "Add a broken link on the pull request")
	testCheckGit(t, dir, "checkout", "main")
	testCheckGit(t, dir, "merge", "--no-ff", "feature", "-m", "Simulate the pull request merge commit")
	code, stdout, stderr = callCheck("--root", dir, "--changed", "--base", "origin/main")
	want := `Checked 3 Markdown files against the merge base with "origin/main": 1 new broken local link, 0 existing broken local links, 0 unverifiable links.` +
		"\n\nNew broken local links:\n" + `notes.md:1: broken link "new-missing.md" (missing path new-missing.md)` + "\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Fatalf("merge checkout comparison: %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestCheckChangedUnderSubdirectory(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "[Outside the selected root](missing.md)\n")
	base := filepath.Join(dir, "manual[dev]")
	readme := put(t, dir, "manual[dev]/README.md", "# Home\n\n[Linked](guide.md#setup)\n")
	put(t, dir, "manual[dev]/guide.md", "# Setup\n")
	commitCheckFixture(t, dir, "Initial docs")
	testCheckGit(t, dir, "branch", "baseline")
	put(t, dir, "manual[dev]/guide.md", "# Usage\n")

	code, stdout, stderr := callCheck("--root", base, "--changed", "--base=baseline")
	want := `Checked 2 Markdown files against the merge base with "baseline": 1 new broken local link, 0 existing broken local links, 0 unverifiable links.` +
		"\n\nNew broken local links:\n" + `README.md:3: broken link "guide.md#setup" (missing heading #setup in guide.md)` + "\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Fatalf("subtree comparison: %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	assertFile(t, readme, "# Home\n\n[Linked](guide.md#setup)\n")
}

func TestCheckChangedBaselineErrors(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "# Home\n")
	commitCheckFixture(t, dir, "Initial docs")

	if code, _, stderr := callCheck("--root", dir, "--changed"); code != 1 ||
		!strings.Contains(stderr, "origin/main") || !strings.Contains(stderr, "fetch-depth: 0") {
		t.Fatalf("expected fetch guidance for missing base, got %d: %s", code, stderr)
	}
	if code, _, stderr := callCheck("--root", dir, "--changed", "--base=--help"); code != 1 ||
		!strings.Contains(stderr, "unavailable") {
		t.Fatalf("flag as base ref: %d: %s", code, stderr)
	}
	if code, _, stderr := callCheck("--root", dir, "--base=HEAD"); code != 2 ||
		!strings.Contains(stderr, "--base requires --changed") {
		t.Fatalf("base flag without changed: %d: %s", code, stderr)
	}
	plain := t.TempDir()
	if code, _, stderr := callCheck("--root", plain, "--changed"); code != 1 ||
		!strings.Contains(stderr, "requires a Git worktree") {
		t.Fatalf("changed outside Git: %d: %s", code, stderr)
	}
}

func TestCheckChangedShallowHistory(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "# Home\n")
	commitCheckFixture(t, dir, "Common history")
	testCheckGit(t, dir, "branch", "feature")
	put(t, dir, "main.md", "# Main\n")
	commitCheckFixture(t, dir, "Advance main")
	testCheckGit(t, dir, "checkout", "feature")
	put(t, dir, "feature.md", "# Feature\n")
	commitCheckFixture(t, dir, "Advance feature")

	holder := t.TempDir()
	shallow := filepath.Join(holder, "shallow")
	testCheckGit(t, holder, "clone", "--no-local", "--depth", "1", "--no-single-branch", "--branch", "feature", dir, shallow)
	code, _, stderr := callCheck("--root", shallow, "--changed")
	if code != 1 || !strings.Contains(stderr, "cannot find a Git merge base") ||
		!strings.Contains(stderr, "fetch-depth: 0") {
		t.Fatalf("shallow history: %d: %s", code, stderr)
	}
}

func TestCheckChangedAfterExactRename(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "[Guide](guide.md)\n")
	from := put(t, dir, "guide.md", "[Old](missing.md)\n[Works](good.md)\n")
	put(t, dir, "good.md", "# Works\n")
	if err := os.Mkdir(filepath.Join(dir, "manual"), 0o755); err != nil {
		t.Fatal(err)
	}
	commitCheckFixture(t, dir, "Initial docs")
	if err := os.Rename(from, filepath.Join(dir, "renamed.md")); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := callCheck("--root", dir, "--changed", "--base", "HEAD")
	if code != 1 || stderr != "" || !strings.Contains(stdout, "README.md:1:") || strings.Contains(stdout, "renamed.md:1:") {
		t.Fatalf("same-directory rename: %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	if err := os.Rename(filepath.Join(dir, "renamed.md"), filepath.Join(dir, "manual", "renamed.md")); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = callCheck("--root", dir, "--changed", "--base", "HEAD")
	if code != 1 || stderr != "" || !strings.Contains(stdout, "manual/renamed.md:2:") {
		t.Fatalf("cross-directory rename: %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestReadCheckBlobBatch(t *testing.T) {
	const batch = "first blob 9\n# Page\n\x00x\nsecond blob 0\n\n"
	blobs := make(map[string][]byte)
	err := readCheckBlobBatch(iotest.OneByteReader(strings.NewReader(batch)), []string{"first", "second"}, blobs)
	if err != nil {
		t.Fatal(err)
	}
	if string(blobs["first"]) != "# Page\n\x00x" || blobs["second"] == nil || len(blobs["second"]) != 0 {
		t.Fatalf("blobs: %q", blobs)
	}
}

func TestReadCheckBlobBatchRejectsInvalidResponses(t *testing.T) {
	for _, tc := range []struct{ batch, want string }{
		{"first missing\n", "unavailable"},
		{"other blob 2\nhi\n", "unavailable"},
		{"first blob -1\n", "invalid Git blob length"},
		{"first blob 134217729\n", "exceeds 128 MiB"},
		{"first blob 2\nh", "read Git blob"},
		{"first blob 2\nhi!", "missing Git blob delimiter"},
		{"first blob 2\nhi\nextra", "unexpected data"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			err := readCheckBlobBatch(strings.NewReader(tc.batch), []string{"first"}, make(map[string][]byte))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

package cli

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCheckJSONReportsFindings(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "README.md", "# Home\n\n[Missing](docs/gone.md)\n[Heading](docs/guide.md?x=1&y=2#none)\n")
	put(t, dir, "docs/guide.md", "# Setup\n")

	code, out, errOut := callCheck("--root", dir, "--format", "json")
	if code != 1 || errOut != "" {
		t.Fatalf("status %d, stderr %q", code, errOut)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"checked_files": float64(2),
		"findings": []any{
			map[string]any{"file": "README.md", "line": float64(3), "link": "docs/gone.md", "target": "docs/gone.md", "reason": "missing_path"},
			map[string]any{"file": "README.md", "line": float64(4), "link": "docs/guide.md?x=1&y=2#none", "target": "docs/guide.md", "reason": "missing_heading", "fragment": "none"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("JSON = %#v; want %#v", got, want)
	}
}

func TestCheckJSONCleanAndChanged(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "README.md", "# Home\n\n[Existing](missing.md)\n")
	commitCheckFixture(t, dir, "Baseline")

	code, out, errOut := callCheck("--root", dir, "--changed", "--base", "HEAD", "--format=json")
	if code != 0 || errOut != "" || out != "{\"checked_files\":1,\"base\":\"HEAD\",\"findings\":[]}\n" {
		t.Fatalf("status %d, stdout %q, stderr %q", code, out, errOut)
	}

	put(t, dir, "new.md", "[New](../ignored.md) [New bad link](never-existed.md)\n")
	code, out, errOut = callCheck("--root", dir, "--changed", "--base", "HEAD", "--format=json")
	var got checkReport
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if code != 1 || errOut != "" || got.CheckedFiles != 2 || got.Base != "HEAD" ||
		len(got.Findings) != 1 || got.Findings[0].File != "new.md" || got.Findings[0].Reason != "missing_path" {
		t.Fatalf("status %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestCheckJSONLeavesCommandErrorsOnStderr(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--format", "xml"}, 2, "--format must be text, json, or github"},
		{[]string{"--format", "json", "--root", filepath.Join(t.TempDir(), "missing")}, 1, "open docs root"},
	} {
		code, out, errOut := callCheck(tc.args...)
		if code != tc.code || out != "" || !strings.Contains(errOut, tc.want) {
			t.Errorf("args %v: status %d, stdout %q, stderr %q", tc.args, code, out, errOut)
		}
	}
}

func TestCheckJSONFailsWhenNoMarkdownIsScanned(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "index.txt", "[Not scanned](gone.md)\n")
	code, out, errOut := callCheck("--root", dir, "--format=json")
	if code != 1 || out != "{\"checked_files\":0,\"findings\":[]}\n" ||
		!strings.Contains(errOut, "no Markdown files found") {
		t.Fatalf("status %d, stdout %q, stderr %q", code, out, errOut)
	}
}

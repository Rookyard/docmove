package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewedPlanSelectsAndApplies(t *testing.T) {
	for _, selectAll := range []bool{true, false} {
		t.Run(map[bool]string{true: "all", false: "one"}[selectAll], func(t *testing.T) {
			dir := t.TempDir()
			install := "## Installation\n\n" + strings.Repeat("Check that the binary is installed in the proper folder.\n", 11)
			usage := "\n## Usage\n\n" + strings.Repeat("Run workbench and confirm that the local example loads.\n", 9)
			before := "# Workbench\n\nSee [Installation](#installation) and [Usage](#usage).\n\n" + install + usage
			readme := put(t, dir, "README.md", before)
			checklist := put(t, dir, "notes.md", "[Install](README.md#installation) and [Use](README.md#usage).\n")
			var out, diag bytes.Buffer
			invoke := func(args ...string) int {
				out.Reset()
				diag.Reset()
				return runPlan(append([]string{"--root", dir}, args...), &out, &diag)
			}
			if code := invoke(); code != 0 {
				t.Fatal(diag.String())
			}
			var plan refactorPlan
			if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
				t.Fatal(err)
			}
			if len(plan.Moves) != 2 || plan.Moves[0].Heading != "installation" || plan.Moves[1].Heading != "usage" {
				t.Fatalf("unexpected plan: %+v", plan)
			}
			if !selectAll {
				plan.Moves[0].Enabled = false
			}
			data, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			name := put(t, dir, "plan.json", string(data))
			if code := invoke("--file", name); code != 0 {
				t.Fatal(diag.String())
			}
			if !strings.Contains(out.String(), "+++ b/docs/usage.md") || strings.Contains(out.String(), "+++ b/docs/installation.md") != selectAll {
				t.Fatal(out.String())
			}
			assertFile(t, readme, before)
			assertRefactorAbsent(t, dir, "docs")
			if code := invoke("--file", name, "--apply"); code != 0 {
				t.Fatal(diag.String())
			}
			want := "[Install](README.md#installation) and [Use](docs/usage.md#usage).\n"
			if selectAll {
				want = strings.Replace(want, "README.md#installation", "docs/installation.md#installation", 1)
			} else {
				assertRefactorAbsent(t, dir, "docs/installation.md")
			}
			assertFile(t, checklist, want)
			if code := invoke("--file", name, "--apply"); code != 1 || !strings.Contains(diag.String(), "changed since") {
				t.Fatalf("expected stale-plan rejection, got %d: %s", code, diag.String())
			}
		})
	}
}

func TestReviewedPlanStopsOnOccupiedNewDestination(t *testing.T) {
	dir := t.TempDir()
	text := "# Workbench\n\n[How to install](#installation)\n\n## Installation\n\n" +
		strings.Repeat("Check that the binary is installed in the proper folder.\n", 10)
	readme := put(t, dir, "README.md", text)
	var plan, diag bytes.Buffer
	if code := runPlan([]string{"--root", dir}, &plan, &diag); code != 0 {
		t.Fatal(diag.String())
	}
	file := put(t, dir, "plan.json", plan.String())
	if err := os.MkdirAll(filepath.Join(dir, "docs", "installation.md"), 0755); err != nil {
		t.Fatal(err)
	}
	if code := runPlan([]string{"--root", dir, "--file", file, "--apply"}, &plan, &diag); code != 1 {
		t.Fatalf("expected the occupied destination to block apply, code=%d: %s", code, diag.String())
	}
	assertFile(t, readme, text)
}

func TestReviewedPlanUsesCustomDestination(t *testing.T) {
	dir := t.TempDir()
	readme := "# Workbench\n\n[How to install](#installation)\n\n## Installation\n\n" +
		strings.Repeat("Check that the binary is installed in the proper folder.\n", 10)
	source := put(t, dir, "README.md", readme)
	incoming := put(t, dir, "notes.md", "[Help](README.md#installation).\n")
	var out, diag bytes.Buffer
	invoke := func(args ...string) int {
		out.Reset()
		diag.Reset()
		return runPlan(append([]string{"--root", dir}, args...), &out, &diag)
	}
	if code := invoke(); code != 0 {
		t.Fatal(diag.String())
	}
	var proposal refactorPlan
	if err := json.Unmarshal(out.Bytes(), &proposal); err != nil {
		t.Fatal(err)
	}
	if len(proposal.Moves) != 1 {
		t.Fatalf("unexpected plan: %+v", proposal)
	}
	proposal.Moves[0].Destination = "guide/setup.md"
	data, err := json.Marshal(proposal)
	if err != nil {
		t.Fatal(err)
	}
	name := put(t, dir, "plan.json", string(data))
	if code := invoke("--file", name); code != 0 || !strings.Contains(out.String(), "+++ b/guide/setup.md") {
		t.Fatalf("preview: %d, stdout %q, stderr %q", code, out.String(), diag.String())
	}
	assertFile(t, source, readme)
	assertRefactorAbsent(t, dir, "guide")
	if code := invoke("--file", name, "--apply"); code != 0 {
		t.Fatal(diag.String())
	}
	assertFile(t, incoming, "[Help](guide/setup.md#installation).\n")
	assertRefactorAbsent(t, dir, "docs/installation.md")
}

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitHeadingIDThroughCheckAndRelocate(t *testing.T) {
	root := t.TempDir()
	source := "# Manual\n\n## Installation { #Install.Reqs data-toc-label=\"Install\" }\n\nInstructions.\n"
	put(t, root, "manual.md", source)
	put(t, root, "guide.md", "# Guide\n")
	note := put(t, root, "notes.md", "[Instructions](manual.md#Install.Reqs)\n")
	if code, out, err := runStructureCLI(root, "check"); code != 0 {
		t.Fatalf("initial check: %d: %s%s", code, out, err)
	}
	if code, out, err := runStructureCLI(root, "relocate", "manual.md#Install.Reqs", "guide.md"); code != 0 || !strings.Contains(out, "(guide.md#Install.Reqs)") {
		t.Fatalf("preview: %d: %s%s", code, out, err)
	}
	assertFile(t, note, "[Instructions](manual.md#Install.Reqs)\n")
	if code, out, err := runStructureCLI(root, "relocate", "manual.md#Install.Reqs", "guide.md", "--apply"); code != 0 {
		t.Fatalf("apply: %d: %s%s", code, out, err)
	}
	assertFile(t, note, "[Instructions](guide.md#Install.Reqs)\n")
	assertFile(t, filepath.Join(root, "guide.md"), strings.Replace(source, "# Manual", "# Guide", 1))
	if code, out, err := runStructureCLI(root, "check"); code != 0 {
		t.Fatalf("final check: %d: %s%s", code, out, err)
	}
}

func TestRelocateRefusesDuplicateExplicitHeadingID(t *testing.T) {
	root := t.TempDir()
	from := put(t, root, "from.md", "## Installation { #setup }\n")
	to := put(t, root, "to.md", "## Configure { #setup }\n")
	code, out, err := runStructureCLI(root, "relocate", "from.md#setup", "to.md", "--apply")
	if code != 1 || !strings.Contains(err, "would duplicate heading #setup") {
		t.Fatalf("apply: %d: %s%s", code, out, err)
	}
	assertFile(t, from, "## Installation { #setup }\n")
	assertFile(t, to, "## Configure { #setup }\n")
}

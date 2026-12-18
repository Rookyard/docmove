package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPlanSnapshot(t *testing.T) {
	start := planSnapshot(map[string][]byte{"a.md": []byte("alpha\x00"), "b.md": []byte("beta")})
	if start != planSnapshot(map[string][]byte{"b.md": []byte("beta"), "a.md": []byte("alpha\x00")}) {
		t.Fatal("snapshot changed with input order")
	}
	for _, changed := range []map[string][]byte{
		{"a.md": []byte("alpha"), "b.md": []byte("\x00beta")},
		{"renamed.md": []byte("alpha\x00"), "b.md": []byte("beta")},
		{"a.md": []byte("alpha\x00"), "b.md": []byte("beta"), "new.md": nil},
	} {
		if start == planSnapshot(changed) {
			t.Errorf("snapshot ignored a tree change: %#v", changed)
		}
	}
}

func TestReadEditablePlan(t *testing.T) {
	want := refactorPlan{
		Version: planVersion, Snapshot: planSnapshot(nil),
		Moves: []planEntry{
			{"README.md", "install", "docs/install.md", "standalone", true},
			{"README.md", "usage", "docs/usage.md", "standalone", false},
		},
	}
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readPlan(strings.NewReader(string(raw)))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip: got %#v, err %v", got, err)
	}
}

func TestReadPlanErrors(t *testing.T) {
	const move = `{"source":"README.md","heading":"install","destination":"docs/install.md","enabled":true}`
	makePlan := func(entries string) string {
		return `{"version":1,"snapshot":"` + planSnapshot(nil) + `","moves":[` + entries + `]}`
	}
	for _, test := range []struct{ name, input, message string }{
		{"version", strings.Replace(makePlan(move), `"version":1`, `"version":2`, 1), "version"},
		{"unknown", makePlan(strings.Replace(move, "enabled", "enable", 1)), "unknown field"},
		{"no enabled", makePlan(strings.Replace(move, `,"enabled":true`, "", 1)), "must set enabled"},
		{"null enabled", makePlan(strings.Replace(move, `"enabled":true`, `"enabled":null`, 1)), "must set enabled"},
		{"unsafe path", makePlan(strings.Replace(move, "docs/install.md", "../install.md", 1)), "relative Markdown"},
		{"invalid heading", makePlan(strings.Replace(move, `"heading":"install"`, `"heading":"#install"`, 1)), "heading slug"},
		{"duplicate section", makePlan(move + "," + strings.Replace(move, "docs/install.md", "docs/setup.md", 1)), "duplicates"},
		{"duplicate destination", makePlan(move + "," + strings.Replace(move, `"heading":"install"`, `"heading":"usage"`, 1)), "duplicates"},
		{"invalid snapshot", strings.Replace(makePlan(move), planSnapshot(nil), "0123", 1), "SHA-256"},
		{"second JSON value", makePlan(move) + " {}", "single JSON object"},
		{"many moves", makePlan(strings.Repeat(move+",", maxPlanMoves) + move), "limit"},
		{"huge input", strings.Repeat(" ", maxPlanBytes+1), "1 MiB"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := readPlan(strings.NewReader(test.input))
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("got %v, want %q", err, test.message)
			}
		})
	}
}

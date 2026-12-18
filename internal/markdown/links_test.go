package markdown

import (
	"reflect"
	"strings"
	"testing"
)

func TestLinkSpans(t *testing.T) {
	src := "# [Intro](guide.md)\r\n\r\n" +
		"![cover](<img/my cover.png> \"caption\") and [**code `]`**](a(b).md 'title').\r\n" +
		"[photo ![inset](pic.png)](album.md) [empty]() [escaped](x\\(1\\).md)\r\n" +
		"[ref][] [shortcut] [text][ref] ![ref]\r\n\r\n" +
		"[ref]:\r\n  <reference target.md> 'title'\r\n" +
		"[shortcut]: #now\r\n\r\n" +
		"> [nested](\r\n>   quoted.md)\r\n\r\n" +
		"- [list](\r\n  item.md)\r\n\r\n" +
		"| one | two |\r\n| --- | --- |\r\n| [table](cells.md) | x |"
	want := []string{
		"guide.md", "img/my cover.png", "a(b).md", "pic.png", "album.md", "x\\(1\\).md",
		"reference target.md", "#now", "quoted.md", "item.md", "cells.md",
	}
	var got []string
	for _, span := range LinkSpans([]byte(src)) {
		got = append(got, span.Target)
		if src[span.Start:span.End] != span.Target {
			t.Fatalf("wrong bytes at %d:%d for %q", span.Start, span.End, span.Target)
		}
		switch span.Target {
		case "reference target.md":
			if !span.Reference || span.Label != "ref" {
				t.Fatalf("missing definition metadata: %+v", span)
			}
		case "#now":
			if !span.Reference || span.Label != "shortcut" {
				t.Fatalf("missing definition metadata: %+v", span)
			}
		default:
			if span.Reference {
				t.Fatalf("inline link treated as definition: %+v", span)
			}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("targets: %q\nwant:    %q", got, want)
	}
}

func TestLinkSpansSkipCodeAndComments(t *testing.T) {
	src := "`[inline](ignored.md)` \\[escaped](ignored.md) <img src=\"pic.png\"> [real](actual.md)\n\n" +
		"<!--\n[fake]: ignored.md\n[html](ignored.md)\n-->\n\n" +
		"```md\n[fence](ignored.md)\n[fenced-ref]: ignored.md\n```\n\n" +
		"    [indented](ignored.md)\n    [indented-ref]: ignored.md\n\n" +
		"Text <!-- [hidden](ignored.md) --> and [last](last.md).\n" +
		"[not-a-definition]: ignored.md\n"
	spans := LinkSpans([]byte(src))
	if len(spans) != 3 || spans[0].Target != "pic.png" || spans[1].Target != "actual.md" || spans[2].Target != "last.md" {
		t.Fatalf("unexpected spans: %+v", spans)
	}
}

func TestReferenceUsesInOriginalDocument(t *testing.T) {
	src := []byte("# Intro\n[label](direct.md) and not a [citation].\n\n## Moved\n![photo][label] [label][] [label].\n\n## Other\n\n[label]: photo.png\n")
	start := strings.Index(string(src), "## Moved")
	end := strings.Index(string(src), "## Other")
	if !ReferenceUses(src, start, end) {
		t.Fatal("references with definitions outside the range were missed")
	}
	if ReferenceUses(src, 0, start) || ReferenceUses(src, end, len(src)) {
		t.Fatal("plain text, inline links, and definitions aren't reference uses")
	}
	if !ReferenceUses(src, 0, len(src)) || ReferenceUses(src[start:end], 0, end-start) {
		t.Fatal("references should depend on actual definitions, not bracket syntax")
	}
}

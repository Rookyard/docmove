package main

import (
	"strings"
	"testing"
)

func TestLiteralHTMLLinks(t *testing.T) {
	src := []byte("Start <a data-href='decoy.md' HREF='one.md#x'>one</a> and `<a href='code.md'>`.\n\n" +
		"<div>\n<!-- <img src='comment.png'> -->\n<script>const demo = '<img src=\"script.png\">';</script>\n" +
		"<IMG\n alt='x > y' src=\"images/pic.png\" src='duplicate.png'>\n" +
		"<a href='{{repo.html_url}}'>dynamic</a>\n<img src=plain.png/>\n<img src=unquoted.png />\n<a href=\"two.md\">two</a>\n</div>\n\n" +
		"```md\n<img src='fenced.png'>\n```\n")
	var got []string
	for _, span := range linkSpans(src) {
		got = append(got, span.Target)
		if !span.html || string(src[span.Start:span.End]) != span.Target {
			t.Fatalf("bad HTML link span: %+v", span)
		}
	}
	if strings.Join(got, " ") != "one.md#x images/pic.png plain.png/ unquoted.png two.md" {
		t.Fatalf("unexpected HTML targets: %v", got)
	}
}

func TestMoveAndCheckLiteralHTML(t *testing.T) {
	root := t.TempDir()
	putMove(t, root, "docs/assets/pic.png", "image", 0o644)
	putMove(t, root, "docs/topic.md", "# Topic\n\n<img alt='A > B' src='assets/pic.png'>\n", 0o644)
	putMove(t, root, "README.md", "See <a href=docs/topic.md#topic>the topic</a>.\n", 0o644)
	out, errout, status := callMove(root, "docs/topic.md", "manual/smart/topic.md", "--dry-run")
	if status != 0 || !strings.Contains(out, "../../docs/assets/pic.png") || !strings.Contains(out, "manual/smart/topic.md#topic") {
		t.Fatalf("unexpected preview (%d):\n%s\n%s", status, out, errout)
	}
	assertMoveMissing(t, root, "manual/smart/topic.md")
	_, errout, status = callMove(root, "docs/topic.md", "manual/smart/topic.md", "--apply")
	if status != 0 {
		t.Fatalf("unexpected move (%d):\n%s", status, errout)
	}
	assertMoveFile(t, root, "manual/smart/topic.md", "# Topic\n\n<img alt='A > B' src='../../docs/assets/pic.png'>\n")
	assertMoveFile(t, root, "README.md", "See <a href=manual/smart/topic.md#topic>the topic</a>.\n")
	findings := checkDocs(map[string][]byte{"README.md": []byte("Intro.\n\n<img src='missing.png'>\n")}, func(string) pathCheck { return pathCheck{missing: true} })
	if len(findings) != 1 || findings[0].line != 3 || findings[0].target != "missing.png" {
		t.Fatalf("unexpected HTML image findings: %v", findings)
	}
}

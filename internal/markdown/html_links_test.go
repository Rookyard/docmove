package markdown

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
	for _, span := range LinkSpans(src) {
		got = append(got, span.Target)
		if !span.IsHTML() || string(src[span.Start:span.End]) != span.Target {
			t.Fatalf("bad HTML link span: %+v", span)
		}
	}
	if strings.Join(got, " ") != "one.md#x images/pic.png plain.png/ unquoted.png two.md" {
		t.Fatalf("unexpected HTML targets: %v", got)
	}
}

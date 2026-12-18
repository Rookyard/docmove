package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestHeadingSpans(t *testing.T) {
	source := strings.Join([]string{
		"before",
		"",
		"  # Install &amp; **Run** ###",
		"",
		"  Multi",
		"  line",
		"  -----",
		"",
		"\x60\x60\x60md",
		"## Not a heading",
		"\x60\x60\x60",
		"",
		"<!--",
		"## Not a heading either",
		"-->",
		"",
		"    # Indented code",
		"",
		"> ## Quoted",
		"",
		"##",
		"# End",
	}, "\r\n")
	h := headings([]byte(source))
	var got, slugs []string
	for _, x := range h {
		got = append(got, source[x.Start:x.End])
		slugs = append(slugs, x.Slug)
	}
	want := []string{
		"  # Install &amp; **Run** ###\r\n",
		"  Multi\r\n  line\r\n  -----\r\n",
		"##\r\n",
		"# End",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("heading ranges:\n got %q\nwant %q", got, want)
	}
	if want := []string{"install--run", "multi-line", "", "end"}; !reflect.DeepEqual(slugs, want) {
		t.Fatalf("slugs: got %q, want %q", slugs, want)
	}
}

func TestHeadingSlugs(t *testing.T) {
	source := []byte("# Setup\n# Setup-1\n# Setup\n> ## Setup\n\n# Setup\n" +
		"\n## This'll be a _Helpful_ Section About the Greek Letter Θ!\n" +
		"## `Some_Code` and [link text](other.md) 🐱\n" +
		"## 中文 café &amp; Crème\n")
	var got []string
	for _, h := range headings(source) {
		got = append(got, h.Slug)
	}
	want := []string{"setup", "setup-1", "setup-2", "setup-4", "thisll-be-a-helpful-section-about-the-greek-letter-θ", "some_code-and-link-text-", "中文-café--crème"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("slugs: got %q, want %q", got, want)
	}
	all := allHeadings(source)
	if len(all) != len(want)+1 || all[3].Slug != "setup-3" {
		t.Fatalf("nested heading not reflected in slug sequence: %#v", all)
	}
}

func TestHeadingNotBlankArm(t *testing.T) {
	src := []byte("## Foo\n\n---\n\n#nospace\n=\n\n#")
	h := headings(src)
	if len(h) != 3 || h[0].Slug != "foo" || h[1].Slug != "nospace" || h[2].Slug != "" ||
		string(src[h[1].Start:h[1].End]) != "#nospace\n=\n" || string(src[h[2].Start:h[2].End]) != "#" {
		t.Fatalf("got %#v", h)
	}
}

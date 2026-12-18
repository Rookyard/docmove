package markdown

import (
	"bytes"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Heading describes a heading’s byte span, display title, and anchor.
type Heading struct {
	Start, End, Level int
	Slug, Title       string
	Explicit          bool
}

type headingPosition struct {
	parser.BlockParser
}

func (p headingPosition) Open(parent ast.Node, reader text.Reader, ctx parser.Context) (ast.Node, parser.State) {
	_, line := reader.PeekLine()
	node, state := p.BlockParser.Open(parent, reader, ctx)
	if node != nil {
		// Goldmark otherwise drops heading markers and Setext underlines.
		node.SetAttributeString("docmove-line", line)
	}
	return node, state
}

var headingParser = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithBlockParsers(
		util.Prioritized(headingPosition{parser.NewSetextHeadingParser(parser.WithHeadingAttribute())}, 99),
		util.Prioritized(headingPosition{parser.NewATXHeadingParser(parser.WithHeadingAttribute())}, 599),
	)),
).Parser()

// TopLevelHeadings returns headings outside block quotes, lists, and other containers.
func TopLevelHeadings(src []byte) []Heading {
	return readHeadings(src, true)
}

// AllHeadings includes headings nested in other blocks.
func AllHeadings(src []byte) []Heading {
	return readHeadings(src, false)
}

func readHeadings(src []byte, topLevel bool) []Heading {
	doc := headingParser.Parse(text.NewReader(src))
	used := make(map[string]bool)
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); entering && ok {
			if id := explicitHeadingID(h); id != "" {
				used[id] = true
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	next := make(map[string]int)
	var result []Heading
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := n.(*ast.Heading)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		title := headingTitle(h, src)
		id := explicitHeadingID(h)
		slug := id
		if id == "" {
			base := HeadingSlug(title)
			slug = base
			for used[slug] {
				next[base]++
				slug = base + "-" + strconv.Itoa(next[base])
			}
			used[slug] = true
		}
		if topLevel && h.Parent() != doc {
			return ast.WalkSkipChildren, nil
		}

		attrs, _ := h.AttributeString("docmove-line")
		line := attrs.(text.Segment)
		start := line.Start
		if h.Lines().Len() != 0 && h.Lines().At(0).Start < start {
			start = h.Lines().At(0).Start
		}
		start = bytes.LastIndexByte(src[:start], '\n') + 1
		result = append(result, Heading{start, line.Stop, h.Level, slug, title, id != ""})
		return ast.WalkSkipChildren, nil
	})
	return result
}

func explicitHeadingID(h *ast.Heading) string {
	attr, _ := h.AttributeString("id")
	id, _ := attr.([]byte)
	return string(id)
}

// DuplicateHeadingID returns an explicitly assigned ID used more than once.
func DuplicateHeadingID(hs []Heading) string {
	seen := make(map[string]bool)
	for _, h := range hs {
		if h.Explicit && seen[h.Slug] {
			return h.Slug
		}
		seen[h.Slug] = true
	}
	return ""
}

func headingTitle(h *ast.Heading, src []byte) string {
	var title strings.Builder
	_ = ast.Walk(h, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Text:
			value := n.Value(src)
			if n.Parent().Kind() == ast.KindCodeSpan {
				title.WriteString(strings.ReplaceAll(strings.ReplaceAll(string(value), "\r\n", " "), "\n", " "))
				break
			}
			if !n.IsRaw() {
				value = util.UnescapePunctuations(value)
				value = util.ResolveNumericReferences(value)
				value = util.ResolveEntityNames(value)
			}
			title.Write(value)
			if n.SoftLineBreak() || n.HardLineBreak() {
				title.WriteByte(' ')
			}
		case *ast.String:
			title.Write(n.Value)
		case *ast.AutoLink:
			title.Write(n.Label(src))
		case *ast.Image:
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(title.String())
}

// HeadingSlug converts a title to an anchor before duplicate IDs are resolved.
func HeadingSlug(title string) string {
	var slug strings.Builder
	for _, r := range title {
		switch {
		case r == ' ':
			slug.WriteByte('-')
		case r == '-', unicode.IsLetter(r), unicode.IsMark(r), unicode.In(r, unicode.Nd, unicode.Nl, unicode.Pc):
			slug.WriteRune(unicode.ToLower(r))
		}
	}
	return slug.String()
}

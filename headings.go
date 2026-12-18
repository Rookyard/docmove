package main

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

type heading struct {
	Start, End, Level int
	Slug, Title       string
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
		util.Prioritized(headingPosition{parser.NewSetextHeadingParser()}, 99),
		util.Prioritized(headingPosition{parser.NewATXHeadingParser()}, 599),
	)),
).Parser()

func headings(src []byte) []heading {
	return readHeadings(src, true)
}

func allHeadings(src []byte) []heading {
	return readHeadings(src, false)
}

func readHeadings(src []byte, topLevel bool) []heading {
	doc := headingParser.Parse(text.NewReader(src))
	used := make(map[string]bool)
	next := make(map[string]int)
	var result []heading
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := n.(*ast.Heading)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		title := headingTitle(h, src)
		base := headingSlug(title)
		slug := base
		for used[slug] {
			next[base]++
			slug = base + "-" + strconv.Itoa(next[base])
		}
		used[slug] = true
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
		result = append(result, heading{start, line.Stop, h.Level, slug, title})
		return ast.WalkSkipChildren, nil
	})
	return result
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

func headingSlug(title string) string {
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

package main

import (
	"bytes"
	"sort"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

type linkSpan struct {
	Start, End int
	Target     string
	Reference  bool
	Label      string
	html       bool
	quote      byte
}

type linkParser struct {
	parser.InlineParser
	spans map[ast.Node]linkSpan
}

func (p *linkParser) CloseBlock(node ast.Node, r text.Reader, context parser.Context) {
	p.InlineParser.(parser.CloseBlocker).CloseBlock(node, r, context)
}

func (p *linkParser) Parse(parent ast.Node, r text.Reader, context parser.Context) ast.Node {
	line, _ := r.PeekLine()
	start := -1
	if bytes.HasPrefix(line, []byte("](")) {
		n, position := r.Position()
		r.Advance(2)
		start = destinationStart(r)
		r.SetPosition(n, position)
	}

	node := p.InlineParser.Parse(parent, r, context)
	if start < 0 {
		return node
	}
	var destination []byte
	switch node := node.(type) {
	case *ast.Link:
		if node.Reference == nil {
			destination = node.Destination
		}
	case *ast.Image:
		if node.Reference == nil {
			destination = node.Destination
		}
	}
	if span, ok := makeLinkSpan(r.Source(), start, destination); ok && len(destination) > 0 {
		p.spans[node] = span
	}
	return node
}

func definitionSpan(src []byte, node *ast.LinkReferenceDefinition) (linkSpan, bool) {
	r := text.NewBlockReader(src, node.Lines())
	r.SkipSpaces()
	if r.Peek() != '[' {
		return linkSpan{}, false
	}
	r.Advance(1)
	_, closed := r.FindClosure('[', ']', text.FindClosureOptions{Newline: true, Advance: true})
	if !closed || r.Peek() != ':' {
		return linkSpan{}, false
	}
	r.Advance(1)
	span, ok := makeLinkSpan(src, destinationStart(r), node.Destination)
	span.Reference = true
	span.Label = string(node.Label)
	return span, ok
}

func destinationStart(r text.Reader) int {
	_, _, nonspace := r.SkipSpaces()
	if !nonspace {
		return -1
	}
	if r.Peek() == '<' {
		r.Advance(1)
	}
	_, pos := r.Position()
	return pos.Start
}

func makeLinkSpan(src []byte, start int, destination []byte) (linkSpan, bool) {
	end := start + len(destination)
	if start < 0 || end > len(src) || !bytes.Equal(src[start:end], destination) {
		return linkSpan{}, false
	}
	return linkSpan{Start: start, End: end, Target: string(destination)}, true
}

func parseLinks(src []byte) (ast.Node, map[ast.Node]linkSpan) {
	link := &linkParser{InlineParser: parser.NewLinkParser(), spans: make(map[ast.Node]linkSpan)}
	inlines := parser.DefaultInlineParsers()
	for i, entry := range inlines {
		if entry.Value == link.InlineParser {
			// The default link parser owns delimiter and reference state, so wrap it rather than running a second parser.
			inlines[i].Value = link
			break
		}
	}
	md := goldmark.New(
		goldmark.WithParser(parser.NewParser(
			parser.WithBlockParsers(parser.DefaultBlockParsers()...),
			parser.WithInlineParsers(inlines...),
			parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...),
		)),
		goldmark.WithExtensions(extension.GFM),
	)
	return md.Parser().Parse(text.NewReader(src)), link.spans
}

func linkSpans(src []byte) []linkSpan {
	doc, parsed := parseLinks(src)
	var spans []linkSpan
	ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if span, ok := parsed[node]; ok {
				spans = append(spans, span)
			}
			switch node := node.(type) {
			case *ast.LinkReferenceDefinition:
				if span, ok := definitionSpan(src, node); ok {
					spans = append(spans, span)
				}
			case *ast.RawHTML:
				spans = append(spans, htmlLinkSpans(src, node.Segments)...)
			case *ast.HTMLBlock:
				spans = append(spans, htmlLinkSpans(src, node.Lines())...)
			}
		}
		return ast.WalkContinue, nil
	})
	sort.Slice(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
	return spans
}

func hasReferenceUses(src []byte) bool {
	return referenceUses(src, 0, len(src))
}

func referenceUses(src []byte, start, end int) bool {
	doc, _ := parseLinks(src)
	found := false
	ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch n := node.(type) {
			case *ast.Link:
				found = n.Reference != nil && start <= n.Pos() && n.Pos() < end
			case *ast.Image:
				found = n.Reference != nil && start <= n.Pos() && n.Pos() < end
			}
		}
		if found {
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

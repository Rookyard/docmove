package markdown

import (
	"bytes"
	"regexp"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var anchorTag = regexp.MustCompile(`(?i)<([a-z][a-z0-9:-]*)([^<>]*)>`)
var anchorAttribute = regexp.MustCompile(`(?i)\s(id|name)\s*=\s*(?:"([^"]+)"|'([^']+)'|([^\s"'=<>]+))`)

// AnchorIDs returns heading slugs and literal HTML anchors in src.
func AnchorIDs(src []byte) map[string]bool {
	ids := make(map[string]bool)
	for _, h := range AllHeadings(src) {
		ids[h.Slug] = true
	}
	doc := headingParser.Parse(text.NewReader(src))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var markup []byte
		switch n := n.(type) {
		case *ast.RawHTML:
			markup = n.Segments.Value(src)
		case *ast.HTMLBlock:
			markup = n.Lines().Value(src)
		}
		for _, tag := range anchorTag.FindAllSubmatch(markup, -1) {
			for _, attr := range anchorAttribute.FindAllSubmatch(tag[2], -1) {
				if bytes.EqualFold(attr[1], []byte("name")) && !bytes.EqualFold(tag[1], []byte("a")) {
					continue
				}
				for _, value := range attr[2:] {
					if len(value) != 0 {
						ids[string(util.ResolveEntityNames(util.ResolveNumericReferences(value)))] = true
					}
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return ids
}

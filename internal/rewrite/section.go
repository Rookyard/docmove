package rewrite

import (
	"bytes"

	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/yuin/goldmark/ast"
)

func UnsupportedSection(src []byte) bool {
	if bytes.Contains(src, []byte("[^")) {
		return true
	}
	root := markdown.ParseDocument(src)
	found := false
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && (n.Kind() == ast.KindHTMLBlock || n.Kind() == ast.KindRawHTML) {
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

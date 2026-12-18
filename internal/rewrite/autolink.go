package rewrite

import (
	"bytes"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Rookyard/docmove/internal/linkpath"
	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/Rookyard/docmove/internal/textedit"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type linkableTitle struct {
	title  string
	target anchor
}

var proseParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

func Autolink(files map[string][]byte) map[string][]byte {
	titles, pageTitles := linkableTitles(files)
	out := make(map[string][]byte)
	if len(titles) == 0 {
		return out
	}

	for name, src := range files {
		doc := proseParser.Parse(text.NewReader(src))
		used := linkedTargets(doc, name, pageTitles)
		start := autolinkFrontMatterEnd(src)
		var edits []textedit.Edit
		_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			switch node.(type) {
			case *ast.Blockquote, *ast.Heading:
				return ast.WalkSkipChildren, nil
			case *ast.Paragraph, *ast.TextBlock:
				if !containsRawHTML(node) {
					for _, run := range proseRuns(node) {
						if run.Start >= start {
							edits = appendTitleLinks(edits, src, run, name, titles, used)
						}
					}
				}
				return ast.WalkSkipChildren, nil
			}
			return ast.WalkContinue, nil
		})
		if len(edits) > 0 {
			out[name] = textedit.Apply(src, edits)
		}
	}
	return out
}

func linkableTitles(files map[string][]byte) (map[rune][]linkableTitle, map[string]string) {
	byTitle := make(map[string][]anchor)
	pageTitles := make(map[string]string)
	for name, src := range files {
		start := autolinkFrontMatterEnd(src)
		page := false
		for _, h := range markdown.TopLevelHeadings(src) {
			if h.Start < start {
				continue
			}
			target := anchor{name, h.Slug}
			if h.Level == 1 && !page {
				pageTitles[name] = h.Slug
				target.slug = ""
				page = true
			}
			if plainTitle(h.Title) {
				byTitle[h.Title] = append(byTitle[h.Title], target)
			}
		}
	}

	titles := make(map[rune][]linkableTitle)
	for title, targets := range byTitle {
		var target anchor
		if len(targets) == 1 {
			target = targets[0]
		}
		first, _ := utf8.DecodeRuneInString(title)
		titles[first] = append(titles[first], linkableTitle{title, target})
	}
	for _, group := range titles {
		slices.SortFunc(group, func(a, b linkableTitle) int {
			if len(a.title) != len(b.title) {
				return len(b.title) - len(a.title)
			}
			return strings.Compare(a.title, b.title)
		})
	}
	return titles, pageTitles
}

func plainTitle(title string) bool {
	fields := strings.Fields(title)
	if len(fields) < 2 {
		return false
	}
	first, _ := utf8.DecodeRuneInString(title)
	if !unicode.IsUpper(first) && !unicode.IsTitle(first) {
		return false
	}
	return !strings.ContainsFunc(title, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) &&
			r != ' ' && r != '-' && r != '\'' && r != '’'
	})
}

func linkedTargets(doc ast.Node, from string, pageTitles map[string]string) map[anchor]bool {
	used := make(map[anchor]bool)
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if link, ok := node.(*ast.Link); ok {
				raw := util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(link.Destination)))
				u, err := url.Parse(string(raw))
				if err == nil && !u.IsAbs() && u.Host == "" && u.Path != "" && !strings.HasPrefix(u.Path, "/") {
					file := path.Join(path.Dir(from), u.Path)
					slug := u.Fragment
					if slug == pageTitles[file] {
						slug = ""
					}
					used[anchor{file, slug}] = true
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return used
}

func proseRuns(block ast.Node) []text.Segment {
	var runs []text.Segment
	previousText := false
	for n := block.FirstChild(); n != nil; n = n.NextSibling() {
		t, ok := n.(*ast.Text)
		if !ok || t.IsRaw() {
			previousText = false
			continue
		}
		if previousText && runs[len(runs)-1].Stop == t.Segment.Start {
			runs[len(runs)-1].Stop = t.Segment.Stop
		} else {
			runs = append(runs, t.Segment)
		}
		previousText = true
	}
	return runs
}

func containsRawHTML(node ast.Node) bool {
	found := false
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if n.Kind() == ast.KindRawHTML {
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

func autolinkFrontMatterEnd(src []byte) int {
	data := bytes.TrimPrefix(src, []byte{0xef, 0xbb, 0xbf})
	first, rest, _ := bytes.Cut(data, []byte("\n"))
	first = bytes.TrimSuffix(first, []byte("\r"))
	if !bytes.Equal(first, []byte("---")) && !bytes.Equal(first, []byte("+++")) {
		return 0
	}
	for len(rest) > 0 {
		line, next, _ := bytes.Cut(rest, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if bytes.Equal(line, first) || (bytes.Equal(first, []byte("---")) && bytes.Equal(line, []byte("..."))) {
			return len(src) - len(next)
		}
		rest = next
	}
	return 0
}

func appendTitleLinks(edits []textedit.Edit, src []byte, seg text.Segment, from string, titles map[rune][]linkableTitle, used map[anchor]bool) []textedit.Edit {
	value := string(src[seg.Start:seg.Stop])
	for offset := 0; offset < len(value); {
		r, size := utf8.DecodeRuneInString(value[offset:])
		start := seg.Start + offset
		for _, item := range titles[r] {
			if !strings.HasPrefix(value[offset:], item.title) {
				continue
			}
			end := start + len(item.title)
			if !mentionBoundary(src, start, end) {
				continue
			}
			size = len(item.title)
			if item.target.file != "" && item.target.file != from && !used[item.target] {
				href := titleDestination(from, item.target)
				edits = append(edits, textedit.Edit{Start: start, End: end, Text: "[" + item.title + "](" + href + ")"})
				used[item.target] = true
			}
			break
		}
		offset += size
	}
	return edits
}

func mentionBoundary(src []byte, start, end int) bool {
	before, _ := utf8.DecodeLastRune(src[:start])
	after, n := utf8.DecodeRune(src[end:])
	if wordRune(before) || strings.ContainsRune("/\\.#[]!", before) ||
		wordRune(after) || strings.ContainsRune("/\\#[]", after) {
		return false
	}
	if after == '.' {
		next, _ := utf8.DecodeRune(src[end+n:])
		return !wordRune(next)
	}
	return true
}

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' || r == '-'
}

func titleDestination(from string, target anchor) string {
	parts := strings.Split(linkpath.Relative(path.Dir(from), target.file), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	href := strings.Join(parts, "/")
	if target.slug != "" {
		href += "#" + url.PathEscape(target.slug)
	}
	return markdown.EscapeQuery(href)
}

package rewrite

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/Rookyard/docmove/internal/linkpath"
	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/Rookyard/docmove/internal/textedit"
	"github.com/Rookyard/docmove/internal/workspace"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

type docPart struct {
	file       string
	start, end int
}

type docPlacement struct {
	docPart
	to     string
	offset int
}

func Merge(files map[string][]byte, sources []string, dest string) (map[string][]byte, []string, error) {
	if len(sources) == 0 || !workspace.DocPath(dest) {
		return nil, nil, fmt.Errorf("merge requires Markdown sources and a destination")
	}
	for name := range files {
		if name != dest && strings.EqualFold(name, dest) {
			return nil, nil, fmt.Errorf("%s: destination differs from %s only in case", dest, name)
		}
	}
	var parts []docPart
	if data, ok := files[dest]; ok {
		parts = append(parts, docPart{dest, 0, len(data)})
	}
	consumed := make(map[string]string)
	seen := []string{dest}
	for _, source := range sources {
		if slices.ContainsFunc(seen, func(name string) bool { return strings.EqualFold(name, source) }) {
			return nil, nil, fmt.Errorf("%s: duplicate source or destination", source)
		}
		if overlapsDocPath(seen, source) {
			return nil, nil, fmt.Errorf("%s: source and destination paths overlap", source)
		}
		data, ok := files[source]
		if !ok || !workspace.DocPath(source) {
			return nil, nil, fmt.Errorf("%s: Markdown source not found", source)
		}
		if err := movableMarkup(data, 0, len(data)); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", source, err)
		}
		seen = append(seen, source)
		consumed[source] = dest
		parts = append(parts, docPart{source, 0, len(data)})
	}
	return rewriteStructure(files, map[string][]docPart{dest: parts}, consumed)
}

func Relocate(files map[string][]byte, source, slug, dest string) (map[string][]byte, []string, error) {
	if strings.EqualFold(source, dest) || overlapsDocPath([]string{dest}, source) {
		return nil, nil, fmt.Errorf("source and destination must be separate Markdown files")
	}
	data, ok := files[source]
	if !ok || !workspace.DocPath(source) {
		return nil, nil, fmt.Errorf("%s: Markdown source not found", source)
	}
	target, ok := files[dest]
	if !ok || !workspace.DocPath(dest) {
		return nil, nil, fmt.Errorf("%s: existing Markdown destination not found", dest)
	}
	h := structuralHeadings(data, true)
	first := slices.IndexFunc(h, func(h markdown.Heading) bool { return h.Slug == slug })
	if first < 0 || slug == "" {
		return nil, nil, fmt.Errorf("%s: no heading #%s", source, slug)
	}
	start, end := h[first].Start, len(data)
	for _, next := range h[first+1:] {
		if next.Level <= h[first].Level {
			end = next.Start
			break
		}
	}
	if err := movableMarkup(data, start, end); err != nil {
		return nil, nil, fmt.Errorf("%s#%s: %w", source, slug, err)
	}
	return rewriteStructure(files, map[string][]docPart{
		source: {{source, 0, start}, {source, end, len(data)}},
		dest:   {{dest, 0, len(target)}, {source, start, end}},
	}, nil)
}

func overlapsDocPath(names []string, name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(names, func(other string) bool {
		other = strings.ToLower(other)
		return strings.HasPrefix(name, other+"/") || strings.HasPrefix(other, name+"/")
	})
}

func movableMarkup(src []byte, start, end int) error {
	if start < autolinkFrontMatterEnd(src) {
		return fmt.Errorf("cannot move document front matter into another page")
	}
	if UnsupportedSection(src[start:end]) {
		return fmt.Errorf("cannot move HTML or footnotes; convert or move that markup first")
	}
	doc := markdown.ParseDocument(src)
	var reference bool
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Pos() < start || n.Pos() >= end {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.LinkReferenceDefinition:
			reference = true
		default:
			reference = structureReference(n)
		}
		if reference {
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	if reference {
		return fmt.Errorf("cannot move reference-style links or definitions; convert them to inline links first")
	}
	return nil
}

func structureReference(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.Link:
		return n.Reference != nil
	case *ast.Image:
		return n.Reference != nil
	default:
		return false
	}
}

func structuralHeadings(data []byte, topLevel bool) []markdown.Heading {
	skip := autolinkFrontMatterEnd(data)
	var h []markdown.Heading
	if topLevel {
		h = markdown.TopLevelHeadings(data[skip:])
	} else {
		h = markdown.AllHeadings(data[skip:])
	}
	for i := range h {
		h[i].Start += skip
		h[i].End += skip
	}
	return h
}

func rewriteStructure(files map[string][]byte, layout map[string][]docPart, consumed map[string]string) (map[string][]byte, []string, error) {
	output := make(map[string][]byte, len(layout))
	placements := make(map[string][]docPlacement)
	anchors := make(map[anchor]anchor)
	oldHeadings := make(map[string][]markdown.Heading)
	for _, to := range structuralNames(layout) {
		var joined []byte
		var kinds []ast.NodeKind
		var appended []docPlacement
		type placedHeading struct {
			from string
			old  markdown.Heading
		}
		var expected []placedHeading
		for _, p := range layout[to] {
			data := files[p.file][p.start:p.end]
			if p.file != to {
				joined = separateMarkdown(joined, data)
			}
			offset := len(joined)
			joined = append(joined, data...)
			placement := docPlacement{p, to, offset}
			placements[p.file] = append(placements[p.file], placement)
			if p.file != to {
				appended = append(appended, placement)
			}
			partDoc := markdown.ParseDocument(data)
			kinds = append(kinds, structuralBlocks(partDoc)...)
			if _, read := oldHeadings[p.file]; !read {
				hs := structuralHeadings(files[p.file], false)
				if id := markdown.DuplicateHeadingID(hs); id != "" {
					return nil, nil, fmt.Errorf("%s: ambiguous heading #%s occurs more than once", p.file, id)
				}
				oldHeadings[p.file] = hs
			}
			for _, h := range oldHeadings[p.file] {
				if h.Start >= p.start && h.Start < p.end {
					expected = append(expected, placedHeading{p.file, h})
				}
			}
		}
		final := structuralHeadings(joined, false)
		if id := markdown.DuplicateHeadingID(final); id != "" {
			return nil, nil, fmt.Errorf("%s: joining the sections would duplicate heading #%s", to, id)
		}
		joinedDoc := markdown.ParseDocument(joined)
		if len(final) != len(expected) || !slices.Equal(kinds, structuralBlocks(joinedDoc)) {
			return nil, nil, fmt.Errorf("%s: joining the sections would change the Markdown structure", to)
		}
		var newlyLinked bool
		_ = ast.Walk(joinedDoc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering && structureReference(n) && slices.ContainsFunc(appended, func(p docPlacement) bool {
				return n.Pos() >= p.offset && n.Pos() < p.offset+p.end-p.start
			}) {
				newlyLinked = true
				return ast.WalkStop, nil
			}
			return ast.WalkContinue, nil
		})
		if newlyLinked {
			return nil, nil, fmt.Errorf("%s: joining the sections would activate an existing link reference", to)
		}
		var customIDs map[string]bool
		if original := files[to]; len(appended) != 0 && bytes.ContainsRune(original, '<') {
			customIDs = markdown.AnchorIDs(original[autolinkFrontMatterEnd(original):])
			for _, h := range oldHeadings[to] {
				delete(customIDs, h.Slug)
			}
		}
		for i, old := range expected {
			h := final[i]
			if old.old.Title != h.Title || old.old.Level != h.Level {
				return nil, nil, fmt.Errorf("%s: joining the sections would change heading %q", to, old.old.Title)
			}
			if old.from != to && customIDs[h.Slug] {
				return nil, nil, fmt.Errorf("%s: the new heading #%s conflicts with an existing HTML anchor", to, h.Slug)
			}
			anchors[anchor{old.from, old.old.Slug}] = anchor{to, h.Slug}
		}
		output[to] = joined
	}
	for _, from := range structuralNames(consumed) {
		data := files[from]
		if roots := structuralHeadings(data, true); len(roots) != 0 && roots[0].Slug != "" &&
			len(bytes.TrimSpace(data[:roots[0].Start])) == 0 {
			anchors[anchor{from, ""}] = anchors[anchor{from, roots[0].Slug}]
		}
	}

	edits := make(map[string][]textedit.Edit)
	var warnings []string
	for _, from := range structuralNames(files) {
		src := files[from]
		metadataEnd := autolinkFrontMatterEnd(src)
		for _, l := range markdown.LinkSpans(src) {
			if l.Start < metadataEnd {
				continue
			}
			to, offset := from, 0
			if pieces, moved := placements[from]; moved {
				found := slices.IndexFunc(pieces, func(p docPlacement) bool {
					return l.Start >= p.start && l.End <= p.end && (l.Start < p.end || p.end == len(src))
				})
				if found < 0 {
					return nil, nil, fmt.Errorf("%s: a Markdown link crosses the split", from)
				}
				p := pieces[found]
				to, offset = p.to, p.offset-p.start
			}
			next, warning, err := rewriteStructuralLink(l.Target, from, to, anchors, consumed)
			if warning != "" || err != nil {
				line := bytes.Count(src[:l.Start], []byte("\n")) + 1
				if err != nil {
					return nil, nil, fmt.Errorf("%s:%d: %w", from, line, err)
				}
				warnings = append(warnings, fmt.Sprintf("%s:%d: %s", from, line, warning))
			}
			if next != l.Target {
				edits[to] = append(edits[to], textedit.Edit{Start: l.Start + offset, End: l.End + offset, Text: l.Replacement(next)})
			}
		}
	}
	for to, changes := range edits {
		src, ok := output[to]
		if !ok {
			src = files[to]
		}
		slices.SortFunc(changes, func(a, b textedit.Edit) int { return a.Start - b.Start })
		last := 0
		for _, change := range changes {
			if change.Start < last || change.End > len(src) {
				return nil, nil, fmt.Errorf("%s: Markdown links overlap after joining the sections", to)
			}
			last = change.End
		}
		output[to] = textedit.Apply(src, changes)
	}
	return output, warnings, nil
}

func structuralNames[V any](files map[string]V) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func structuralBlocks(root ast.Node) []ast.NodeKind {
	var kinds []ast.NodeKind
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		kinds = append(kinds, n.Kind())
	}
	return kinds
}

func separateMarkdown(out, next []byte) []byte {
	if len(out) == 0 || len(next) == 0 {
		return out
	}
	eol := "\n"
	if n := bytes.IndexByte(out, '\n'); n > 0 && out[n-1] == '\r' {
		eol = "\r\n"
	}
	if out[len(out)-1] != '\n' {
		out = append(out, eol...)
	}
	line := out[:len(out)-1]
	if len(bytes.TrimSpace(line[bytes.LastIndexByte(line, '\n')+1:])) != 0 {
		out = append(out, eol...)
	}
	return out
}

func rewriteStructuralLink(raw, from, to string, anchors map[anchor]anchor, consumed map[string]string) (string, string, error) {
	value := string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations([]byte(raw)))))
	u, err := url.Parse(value)
	if err != nil {
		if from != to {
			return raw, fmt.Sprintf("could not rebase %q", raw), nil
		}
		return raw, "", nil
	}
	if value == "" || u.IsAbs() || u.Host != "" || strings.HasPrefix(value, "//") {
		return raw, "", nil
	}
	rooted := strings.HasPrefix(u.Path, "/")
	targetAt := func(file string) string {
		switch {
		case rooted:
			return path.Clean(strings.TrimPrefix(u.Path, "/"))
		case u.Path != "":
			return path.Join(path.Dir(file), u.Path)
		default:
			return file
		}
	}
	original := anchor{targetAt(from), u.Fragment}
	target := original
	if mapped, ok := anchors[original]; ok {
		target = mapped
	} else if now, ok := consumed[original.file]; ok {
		if original.slug != "" {
			return raw, "", fmt.Errorf("cannot preserve unresolved heading #%s in %s", original.slug, original.file)
		}
		target.file = now
	}
	if target.file == targetAt(to) && target.slug == u.Fragment {
		return raw, "", nil
	}

	next := ""
	if rooted || target.file != to || target.slug == "" && u.RawQuery == "" && !u.ForceQuery {
		file := target.file
		if !rooted {
			file = linkpath.Relative(path.Dir(to), target.file)
		}
		parts := strings.Split(file, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		next = strings.Join(parts, "/")
		if rooted {
			next = "/" + next
		} else if strings.Contains(parts[0], ":") {
			next = "./" + next
		}
		if strings.HasSuffix(u.Path, "/") && !strings.HasSuffix(next, "/") {
			next += "/"
		}
	}
	if u.RawQuery != "" || u.ForceQuery {
		next += "?" + markdown.EscapeQuery(u.RawQuery)
	}
	if target.slug != "" {
		next += "#" + url.PathEscape(target.slug)
	} else if strings.Contains(value, "#") {
		next += "#"
	}
	return next, "", nil
}

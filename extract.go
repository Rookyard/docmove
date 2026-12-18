package main

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/yuin/goldmark/util"
)

type anchor struct {
	file string
	slug string
}

type replacement struct {
	start, end int
	text       string
}

func extract(files map[string][]byte, source, slug, dest string) (map[string][]byte, []string, error) {
	original, ok := files[source]
	if !ok {
		return nil, nil, fmt.Errorf("%s: Markdown file not found", source)
	}
	if _, exists := files[dest]; exists {
		return nil, nil, fmt.Errorf("%s already exists", dest)
	}

	old := markdown.TopLevelHeadings(original)
	first := slices.IndexFunc(old, func(h markdown.Heading) bool { return h.Slug == slug })
	if first < 0 {
		return nil, nil, fmt.Errorf("%s: no heading #%s", source, slug)
	}
	last := first + 1
	for last < len(old) && old[last].Level > old[first].Level {
		last++
	}
	start, end := old[first].Start, len(original)
	if last < len(old) {
		end = old[last].Start
	}

	if markdown.ReferenceUses(original, start, end) {
		return nil, nil, fmt.Errorf("%s#%s uses reference-style links; convert those links to inline links before moving the section", source, slug)
	}
	sourceLinks := markdown.LinkSpans(original)
	for _, l := range sourceLinks {
		if l.Reference && l.Start >= start && l.Start < end {
			return nil, nil, fmt.Errorf("%s#%s contains a link reference definition; move the definition outside the section first", source, slug)
		}
	}

	without := append(bytes.Clone(original[:start]), original[end:]...)
	moved := bytes.Clone(original[start:end])
	var stays, travels []markdown.Heading
	all := markdown.AllHeadings(original)
	if id := markdown.DuplicateHeadingID(all); id != "" {
		return nil, nil, fmt.Errorf("%s: ambiguous heading #%s occurs more than once", source, id)
	}
	for _, h := range all {
		if h.Start >= start && h.Start < end {
			travels = append(travels, h)
		} else {
			stays = append(stays, h)
		}
	}
	mapping := make(map[string]anchor, len(old))
	if !mapAnchors(mapping, stays, markdown.AllHeadings(without), source) ||
		!mapAnchors(mapping, travels, markdown.AllHeadings(moved), dest) {
		return nil, nil, fmt.Errorf("%s#%s cannot be split without changing the surrounding Markdown structure", source, slug)
	}

	out := map[string][]byte{source: without, dest: moved}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	var warnings []string
	for _, name := range names {
		src := files[name]
		var keep, take []replacement
		links := sourceLinks
		if name != source {
			links = markdown.LinkSpans(src)
		}
		for _, l := range links {
			now := name
			if name == source && l.Start >= start && l.End <= end {
				now = dest
			}
			next, warning := retarget(l.Target, name, now, source, mapping)
			if warning != "" {
				warnings = append(warnings, fmt.Sprintf("%s:%d: %s", name, bytes.Count(src[:l.Start], []byte("\n"))+1, warning))
			}
			if next == l.Target {
				continue
			}
			switch {
			case now == dest:
				take = append(take, replacement{l.Start - start, l.End - start, l.Replacement(next)})
			case name == source && l.Start >= end:
				keep = append(keep, replacement{l.Start - (end - start), l.End - (end - start), l.Replacement(next)})
			default:
				keep = append(keep, replacement{l.Start, l.End, l.Replacement(next)})
			}
		}
		if name == source {
			out[source] = replace(without, keep)
			out[dest] = replace(moved, take)
		} else if len(keep) > 0 {
			out[name] = replace(src, keep)
		}
	}
	return out, warnings, nil
}

func mapAnchors(dst map[string]anchor, before, after []markdown.Heading, file string) bool {
	if len(before) != len(after) {
		return false
	}
	for i, h := range before {
		if h.Title != after[i].Title || h.Level != after[i].Level {
			return false
		}
		dst[h.Slug] = anchor{file, after[i].Slug}
	}
	return true
}

var markdownQuery = strings.NewReplacer("&", "&amp;", "(", "%28", ")", "%29", " ", "%20", "<", "%3C", ">", "%3E")

func retarget(raw, from, now, source string, anchors map[string]anchor) (string, string) {
	value := string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations([]byte(raw)))))
	u, err := url.Parse(value)
	if err != nil {
		if from != now {
			return raw, fmt.Sprintf("could not rebase %q", raw)
		}
		return raw, ""
	}
	if u.IsAbs() || u.Host != "" || strings.HasPrefix(value, "/") || value == "" {
		return raw, ""
	}
	file := from
	if u.Path != "" {
		file = path.Clean(path.Join(path.Dir(from), u.Path))
	}
	target := anchor{file, u.Fragment}
	var warning string
	if file == source && u.Fragment != "" {
		if h, found := anchors[u.Fragment]; found {
			target = h
		} else {
			warning = fmt.Sprintf("could not resolve heading #%s in %s", u.Fragment, source)
		}
	}
	sameBase := path.Dir(from) == path.Dir(now) && u.Path != "" || from == now
	if sameBase && target.file == file && target.slug == u.Fragment {
		return raw, warning
	}
	var rel string
	if now != target.file || (target.slug == "" && u.RawQuery == "" && !u.ForceQuery) {
		parts := strings.Split(relative(path.Dir(now), target.file), "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		rel = strings.Join(parts, "/")
		if strings.Contains(parts[0], ":") {
			rel = "./" + rel
		}
		if strings.HasSuffix(u.Path, "/") && !strings.HasSuffix(rel, "/") {
			rel += "/"
		}
	}
	if u.RawQuery != "" || u.ForceQuery {
		rel += "?" + markdownQuery.Replace(u.RawQuery)
	}
	if target.slug != "" {
		rel += "#" + url.PathEscape(target.slug)
	} else if strings.HasSuffix(value, "#") {
		rel += "#"
	}
	return rel, warning
}

func relative(dir, file string) string {
	var base []string
	if dir != "." {
		base = strings.Split(dir, "/")
	}
	parts := strings.Split(file, "/")
	for len(base) > 0 && len(parts) > 0 && base[0] == parts[0] {
		base, parts = base[1:], parts[1:]
	}
	if len(parts) == 0 && len(base) == 0 {
		return "."
	}
	return strings.TrimSuffix(strings.Repeat("../", len(base))+strings.Join(parts, "/"), "/")
}

func replace(src []byte, edits []replacement) []byte {
	if len(edits) == 0 {
		return src
	}
	var b bytes.Buffer
	offset := 0
	for _, e := range edits {
		b.Write(src[offset:e.start])
		b.WriteString(e.text)
		offset = e.end
	}
	b.Write(src[offset:])
	return b.Bytes()
}

package main

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

type refactorMove struct {
	source, slug, dest string
	reason             string
	after              map[string][]byte
}

type sectionCandidate struct {
	markdown.Heading
	end, lines, words int
	preferred         bool
}

func chooseRefactor(files map[string][]byte, checkDest func(string) error, plan extractor) (*refactorMove, string) {
	return chooseRefactorTarget(files, checkDest, plan, nil)
}

func chooseRefactorTarget(files map[string][]byte, checkDest func(string) error, plan extractor, step *planEntry) (*refactorMove, string) {
	var source string
	for name := range files {
		if !strings.EqualFold(name, "readme.md") && !strings.EqualFold(name, "readme.markdown") {
			continue
		}
		if source != "" {
			return nil, "more than one Markdown README at the docs root; use extract to choose one."
		}
		source = name
	}
	if source == "" {
		return nil, "no Markdown README at the docs root; run from the repo root or use --root."
	}

	if step != nil && step.Source != source {
		return nil, fmt.Sprintf("expected a section from %q", source)
	}

	candidates := refactorCandidates(files[source])
	if len(candidates) == 0 {
		return nil, "no substantial standalone README sections. Use extract to choose a section manually."
	}
	var firstBlocker string
	for _, c := range candidates {
		dest := "docs/" + c.Slug + ".md"
		if step != nil {
			if c.Slug != step.Heading {
				continue
			}
			dest = step.Destination
		}
		var blocker string
		for name := range files {
			if strings.EqualFold(name, dest) {
				blocker = "destination already exists"
				break
			}
		}
		if blocker == "" {
			if err := checkDest(dest); err != nil {
				blocker = err.Error()
			}
		}
		if blocker == "" && unsupportedSection(files[source][c.Start:c.end]) {
			blocker = "section contains HTML or footnote markup"
		}
		var after map[string][]byte
		if blocker == "" {
			var warnings []string
			var err error
			after, warnings, err = plan(files, source, c.Slug, dest)
			if err != nil {
				blocker = err.Error()
			} else if len(warnings) != 0 {
				blocker = warnings[0]
			} else if !readmeLinksTo(after[source], dest) {
				withPointer := addReadmePointer(after[source], c.Title, dest)
				if !readmeLinksTo(withPointer, dest) {
					blocker = "could not add a link to the moved page in the README"
				} else {
					after[source] = withPointer
				}
			}
		}
		if blocker != "" {
			if firstBlocker == "" {
				firstBlocker = fmt.Sprintf("%s#%s: %s", source, c.Slug, blocker)
			}
			continue
		}

		reason := "standalone section"
		if c.preferred {
			reason = "common standalone docs topic"
		}
		reason = fmt.Sprintf("%s, %d nonblank lines, %d words", reason, c.lines, c.words)
		return &refactorMove{source, c.Slug, dest, reason, after}, ""
	}
	if firstBlocker == "" && step != nil {
		return nil, fmt.Sprintf("section #%s is no longer a standalone candidate; check earlier moves", step.Heading)
	}
	return nil, firstBlocker + ". Use extract to choose a move manually."
}

func refactorCandidates(src []byte) []sectionCandidate {
	sections := markdown.TopLevelHeadings(src)
	if len(sections) < 2 {
		return nil
	}
	level := sections[0].Level
	h1s := 0
	for _, h := range sections {
		level = min(level, h.Level)
		if h.Level == 1 {
			h1s++
		}
	}
	first := 0
	var titleEnd int
	if sections[0].Level == 1 {
		first, titleEnd = 1, sections[0].End
		if h1s == 1 {
			level = 2
		}
	}

	names := make(map[string]int)
	for _, h := range markdown.AllHeadings(src) {
		names[markdown.HeadingSlug(h.Title)]++
	}

	var candidates []sectionCandidate
	for i := first; i < len(sections); i++ {
		h := sections[i]
		base := markdown.HeadingSlug(h.Title)
		if h.Level != level || names[base] != 1 || !autoSlug(h.Slug) || reservedTopic(base) {
			continue
		}
		end := len(src)
		for _, next := range sections[i+1:] {
			if next.Level <= h.Level {
				end = next.Start
				break
			}
		}
		if len(bytes.TrimSpace(src[titleEnd:h.Start]))+len(bytes.TrimSpace(src[end:])) == 0 {
			continue
		}
		body := src[h.End:end]
		words := len(bytes.Fields(body))
		lines := 0
		for line := range bytes.SplitSeq(body, []byte{'\n'}) {
			if len(bytes.TrimSpace(line)) != 0 {
				lines++
			}
		}
		if lines < 8 && words < 120 {
			continue
		}
		candidates = append(candidates, sectionCandidate{h, end, lines, words, preferredTopic(base)})
	}
	slices.SortStableFunc(candidates, func(a, b sectionCandidate) int {
		switch {
		case a.preferred != b.preferred:
			if a.preferred {
				return -1
			}
			return 1
		case a.words != b.words:
			return b.words - a.words
		default:
			return b.lines - a.lines
		}
	})
	return candidates
}

func unsupportedSection(src []byte) bool {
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

func readmeLinksTo(src []byte, dest string) bool {
	root := markdown.ParseDocument(src)
	found := false
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		link, ok := n.(*ast.Link)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		value := util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(link.Destination)))
		u, err := url.Parse(string(value))
		if err == nil && !u.IsAbs() && u.Host == "" && path.Clean(u.Path) == dest {
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

var readmeLabel = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "`", "\\`", "*", "\\*", "_", "\\_", "<", "\\<", "&", "\\&")

func addReadmePointer(src []byte, title, dest string) []byte {
	// Put the pointer after the introduction without creating another heading.
	at := len(src)
	for i, h := range markdown.TopLevelHeadings(src) {
		if i != 0 || h.Level != 1 {
			at = h.Start
			break
		}
	}
	eol := "\n"
	if first := bytes.IndexByte(src, '\n'); first > 0 && src[first-1] == '\r' {
		eol = "\r\n"
	}
	out := bytes.Clone(src[:at])
	if len(out) != 0 {
		if !bytes.HasSuffix(out, []byte(eol)) {
			out = append(out, eol...)
		}
		if !bytes.HasSuffix(out, []byte(eol+eol)) {
			out = append(out, eol...)
		}
	}
	label := readmeLabel.Replace(strings.Join(strings.Fields(title), " "))
	out = fmt.Appendf(out, "[%s](%s)%s%s", label, dest, eol, eol)
	return append(out, src[at:]...)
}

func autoSlug(s string) bool {
	if s == "" || len(s) > 80 || !docPath("docs/"+s+".md") {
		return false
	}
	for i, r := range s {
		if 'a' <= r && r <= 'z' || '0' <= r && r <= '9' || i > 0 && r == '-' {
			continue
		}
		return false
	}
	switch s {
	case "aux", "con", "nul", "prn", "com0", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
		"lpt0", "lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9", "readme", "index":
		return false
	}
	return true
}

func reservedTopic(slug string) bool {
	return hasTopic(slug, "about", "overview", "introduction", "features", "table-of-contents", "contents", "toc",
		"license", "licence", "copyright", "legal", "security", "privacy", "credits", "acknowledgments",
		"acknowledgements", "contributing", "contribution", "code-of-conduct", "documentation", "changelog")
}

func preferredTopic(slug string) bool {
	return hasTopic(slug, "installation", "install", "setup", "getting-started", "quickstart", "quick-start",
		"usage", "configuration", "config", "examples", "troubleshooting", "api")
}

func hasTopic(slug string, topics ...string) bool {
	for _, topic := range topics {
		if slug == topic || strings.HasPrefix(slug, topic+"-") {
			return true
		}
	}
	return false
}

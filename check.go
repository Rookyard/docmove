package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const checkUsage = "Usage: docmove check [--root DIR] [--changed [--base REF]]\n"

func runCheck(args []string, stdout, stderr io.Writer) int {
	var dir, base string
	var changed bool
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&dir, "root", ".", "directory containing the docs")
	flags.BoolVar(&changed, "changed", false, "report only new problems since the Git merge base")
	flags.StringVar(&base, "base", defaultCheckBase, "Git ref to compare against with --changed")
	if err := flags.Parse(args); err == flag.ErrHelp {
		fmt.Fprint(stdout, checkUsage)
		return 0
	} else if err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n%s", err, checkUsage)
		return 2
	}
	if flags.NArg() != 0 || dir == "" {
		fmt.Fprintf(stderr, "docmove: check takes no file arguments; use --root DIR\n%s", checkUsage)
		return 2
	}
	var baseGiven bool
	flags.Visit(func(f *flag.Flag) { baseGiven = baseGiven || f.Name == "base" })
	if base == "" || baseGiven && !changed {
		fmt.Fprintf(stderr, "docmove: --base requires --changed and a nonempty Git ref\n%s", checkUsage)
		return 2
	}
	dir = filepath.Clean(dir)
	info, err := os.Lstat(dir)
	if err != nil {
		fmt.Fprintf(stderr, "docmove: open docs root: %v\n", err)
		return 1
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		fmt.Fprintf(stderr, "docmove: refusing symlink docs root %q\n", dir)
		return 1
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		fmt.Fprintf(stderr, "docmove: open docs root: %v\n", err)
		return 1
	}
	defer root.Close()

	files, err := readDocs(root)
	if err != nil {
		fmt.Fprintf(stderr, "docmove: scan Markdown: %v\n", err)
		return 1
	}
	findings := checkDocs(files, func(name string) pathCheck { return checkPath(root, name) })
	if changed {
		baseline, err := readCheckBaseline(dir, base)
		if err != nil {
			fmt.Fprintf(stderr, "docmove: %v\n", err)
			return 1
		}
		old := checkDocs(baseline.files, baseline.checkPath)
		findings = newCheckFindings(old, findings, baseline.files, files)
	}
	for _, finding := range findings {
		fmt.Fprintln(stdout, finding)
	}
	if len(findings) != 0 {
		return 1
	}
	if changed {
		fmt.Fprintf(stdout, "Checked %d Markdown file(s): no new broken local links since the merge base with %s.\n", len(files), base)
	} else {
		fmt.Fprintf(stdout, "Checked %d Markdown file(s): no broken local links.\n", len(files))
	}
	return 0
}

type pathCheck struct {
	missing bool
	file    bool
	err     error
}

type checkFinding struct {
	source, target, fragment, raw string
	line                          int
	missingPath                   bool
	err                           error
}

func (f checkFinding) String() string {
	switch {
	case f.err != nil:
		return fmt.Sprintf("%s:%d: cannot check %q: %v", f.source, f.line, f.raw, f.err)
	case f.missingPath:
		return fmt.Sprintf("%s:%d: broken link %q (missing path %s)", f.source, f.line, f.raw, f.target)
	default:
		return fmt.Sprintf("%s:%d: broken link %q (missing heading #%s in %s)", f.source, f.line, f.raw, f.fragment, f.target)
	}
}

func checkDocs(files map[string][]byte, lookup func(string) pathCheck) []checkFinding {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	paths := make(map[string]pathCheck)
	anchors := make(map[string]map[string]bool)
	var findings []checkFinding
	for _, name := range names {
		src := files[name]
		line, offset := 1, 0
		for _, link := range linkSpans(src) {
			line += bytes.Count(src[offset:link.Start], []byte("\n"))
			offset = link.Start
			if link.Reference && strings.HasPrefix(link.Label, "^") {
				continue
			}
			target, fragment, directory, ok := checkTarget(name, link.Target)
			if !ok {
				continue
			}
			state, checked := paths[target]
			if !checked {
				state = lookup(target)
				paths[target] = state
			}
			targetSrc, markdown := files[target]
			finding := checkFinding{source: name, target: target, fragment: fragment, raw: link.Target, line: line}
			switch {
			case state.err != nil:
				finding.err = state.err
				findings = append(findings, finding)
			case state.missing || directory && state.file:
				finding.missingPath = true
				findings = append(findings, finding)
			case fragment != "" && markdown:
				ids, indexed := anchors[target]
				if !indexed {
					ids = checkAnchors(targetSrc)
					anchors[target] = ids
				}
				if !ids[fragment] {
					findings = append(findings, finding)
				}
			}
		}
	}
	return findings
}

var sourceLines = regexp.MustCompile(`^L[0-9]+(?:-L[0-9]+)?$`)

func checkTarget(from, raw string) (target, fragment string, dir, ok bool) {
	value := string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations([]byte(raw)))))
	if value == "" || strings.HasPrefix(value, "//") {
		return "", "", false, false
	}
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || strings.ContainsRune(u.Path, '\\') {
		return "", "", false, false
	}
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return "", "", false, false
	}

	target = from
	switch {
	case strings.HasPrefix(u.Path, "/"):
		target = path.Clean(strings.TrimPrefix(u.Path, "/"))
	case u.Path != "":
		target = path.Clean(path.Join(path.Dir(from), u.Path))
	}
	if !fs.ValidPath(target) || !filepath.IsLocal(filepath.FromSlash(target)) || strings.ContainsRune(target, '\x00') {
		return "", "", false, false
	}
	fragment = u.Fragment
	if strings.Contains(fragment, ":~:") || sourceLines.MatchString(fragment) ||
		strings.HasPrefix(fragment, "user-content-fn-") || strings.HasPrefix(fragment, "user-content-fnref-") {
		fragment = ""
	}
	return target, fragment, strings.HasSuffix(u.Path, "/"), true
}

// Check each component without following symlinks, like the Markdown scanner.
func checkPath(root *os.Root, name string) pathCheck {
	parts := strings.Split(name, "/")
	for i := range parts {
		here := filepath.FromSlash(strings.Join(parts[:i+1], "/"))
		info, err := root.Lstat(here)
		if errors.Is(err, fs.ErrNotExist) {
			return pathCheck{missing: true}
		}
		if err != nil {
			return pathCheck{err: err}
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return pathCheck{}
		}
		if i < len(parts)-1 && !info.IsDir() {
			return pathCheck{missing: true}
		}
		if i == len(parts)-1 {
			return pathCheck{file: !info.IsDir()}
		}
	}
	return pathCheck{}
}

var anchorTag = regexp.MustCompile(`(?i)<([a-z][a-z0-9:-]*)([^<>]*)>`)
var anchorAttribute = regexp.MustCompile(`(?i)\s(id|name)\s*=\s*(?:"([^"]+)"|'([^']+)'|([^\s"'=<>]+))`)

func checkAnchors(src []byte) map[string]bool {
	ids := make(map[string]bool)
	for _, h := range allHeadings(src) {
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

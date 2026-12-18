package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type autoEdit struct {
	reason  string
	after   map[string][]byte
	created map[string]string
	removed []string
}

func runAutoRefactor(args []string, stdout, stderr io.Writer) int {
	return runWorkspaceEdit(args, "refactor --auto", stdout, stderr, func(root *os.Root, files map[string][]byte) *autoEdit {
		return chooseAutoEdit(root, files)
	})
}

func runAutolink(args []string, stdout, stderr io.Writer) int {
	return runWorkspaceEdit(args, "autolink", stdout, stderr, func(root *os.Root, files map[string][]byte) *autoEdit {
		after := autolink(files)
		if len(after) == 0 {
			return nil
		}
		edit := &autoEdit{reason: "Link unambiguous titles", after: after}
		if addsBrokenLinks(root, files, edit) {
			return nil
		}
		return edit
	})
}

func runWorkspaceEdit(args []string, name string, stdout, stderr io.Writer, propose func(*os.Root, map[string][]byte) *autoEdit) int {
	if len(args) == 1 && helpFlag(args[0]) {
		fmt.Fprintf(stdout, "Usage: docmove %s [--root DIR] [--dry-run | --apply]\n", name)
		return 0
	}
	cmd, err := parse(append([]string{"refactor"}, args...))
	if err != nil {
		fmt.Fprintln(stderr, "docmove:", err)
		return 2
	}
	if err := workspaceEdit(cmd, stdout, stderr, propose); err != nil {
		fmt.Fprintln(stderr, "docmove:", err)
		return 1
	}
	return 0
}

func workspaceEdit(cmd command, stdout, stderr io.Writer, propose func(*os.Root, map[string][]byte) *autoEdit) error {
	location := filepath.Clean(cmd.root)
	info, err := os.Lstat(location)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("project root must be a directory and not a symlink: %q", cmd.root)
	}
	root, err := os.OpenRoot(location)
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := readDocs(root)
	if err != nil {
		return err
	}
	edit := propose(root, files)
	if edit == nil {
		fmt.Fprintln(stderr, "No safe changes suggested.")
		return nil
	}
	fmt.Fprintln(stderr, "Proposed:", edit.reason)
	if len(edit.removed) != 0 {
		if !cmd.apply {
			return previewStructuralChanges(stdout, files, edit.after, edit.removed)
		}
		if err := applyStructuralChanges(root, files, edit.after, edit.removed); err != nil {
			return err
		}
	} else {
		changed := changedFiles(files, edit.after)
		if !cmd.apply {
			return preview(stdout, files, edit.after, changed)
		}
		if err := applyReviewed(root, files, edit.after, changed, edit.created); err != nil {
			return err
		}
	}
	fmt.Fprintf(stdout, "Updated %d file(s).\n", len(changedFiles(files, edit.after))+len(edit.removed))
	return nil
}

func chooseAutoEdit(root *os.Root, files map[string][]byte) *autoEdit {
	names := make([]string, 0, len(files))
	words := make(map[string]int, len(files))
	for name, src := range files {
		names = append(names, name)
		words[name] = len(bytes.Fields(src))
	}
	slices.SortFunc(names, func(a, b string) int {
		if words[a] != words[b] {
			return words[b] - words[a]
		}
		return strings.Compare(a, b)
	})

	for _, name := range names {
		if words[name] < 600 || excludedAutoPage(name) {
			continue
		}
		stem := strings.TrimSuffix(path.Base(name), path.Ext(name))
		if !autoSlug(stem) && stem != "README" && stem != "index" {
			continue
		}
		for _, section := range refactorCandidates(files[name]) {
			if section.words < 160 || words[name]-section.words < 220 {
				continue
			}
			basename := strings.ToLower(stem) + "--" + section.Slug + ".md"
			dest := path.Join(path.Dir(name), basename)
			if slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, dest) }) || checkNew(root, dest) != nil {
				continue
			}
			if unsupportedSection(files[name][section.Start:section.end]) {
				continue
			}
			after, warnings, err := extract(files, name, section.Slug, dest)
			if err != nil || len(warnings) != 0 {
				continue
			}
			target := (&url.URL{Path: basename}).String()
			if !readmeLinksTo(after[name], target) {
				after[name] = addReadmePointer(after[name], section.Title, target)
			}
			edit := &autoEdit{
				reason: fmt.Sprintf("Split %s#%s into %s (%d words)", name, section.Slug, dest, section.words),
				after:  after, created: map[string]string{dest: name},
			}
			if !addsBrokenLinks(root, files, edit) {
				return edit
			}
		}
	}

	// A merge removes a page. Leave static site navigation alone unless
	// its configuration can be updated as part of the same edit.
	if hasStaticSiteConfig(root) {
		return nil
	}
	slices.Sort(names)
	for _, name := range names {
		if words[name] < 30 || words[name] > 250 || strings.Contains(path.Base(name), "--") || excludedAutoPage(name) {
			continue
		}
		stem := strings.TrimSuffix(name, path.Ext(name))
		for _, suffix := range []string{"-faq", "-troubleshooting", "-examples"} {
			base, ok := strings.CutSuffix(stem, suffix)
			if !ok || path.Base(base) == "." || strings.HasSuffix(base, "/") || base == "" {
				continue
			}
			dest := base + path.Ext(name)
			if words[dest] < 40 || words[name]+words[dest] > 450 || excludedAutoPage(dest) {
				continue
			}
			if checkStructuralDeletes(root, []string{name}) != nil {
				continue
			}
			after, warnings, err := mergeDocs(files, []string{name}, dest)
			if err != nil || len(warnings) != 0 {
				continue
			}
			edit := &autoEdit{
				reason: fmt.Sprintf("Combine %s into %s (matching topic, %d words together)", name, dest, words[name]+words[dest]),
				after:  after, removed: []string{name},
			}
			if !addsBrokenLinks(root, files, edit) {
				return edit
			}
		}
	}
	return nil
}

func excludedAutoPage(name string) bool {
	return reservedTopic(strings.ToLower(strings.TrimSuffix(path.Base(name), path.Ext(name))))
}

func hasStaticSiteConfig(root *os.Root) bool {
	for _, name := range []string{"mkdocs.yml", "mkdocs.yaml", "hugo.toml", "hugo.yaml", "hugo.json", "_config.yml", "docusaurus.config.js", "docusaurus.config.ts"} {
		if _, err := root.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

func addsBrokenLinks(root *os.Root, files map[string][]byte, edit *autoEdit) bool {
	tree := make(map[string][]byte, len(files))
	for name, data := range files {
		tree[name] = data
	}
	for name, data := range edit.after {
		tree[name] = data
	}
	for _, name := range edit.removed {
		delete(tree, name)
	}
	type issue struct{ source, target, fragment, raw string }
	known := make(map[issue]int)
	for _, f := range checkDocs(files, func(name string) pathCheck { return checkPath(root, name) }) {
		known[issue{f.source, f.target, f.fragment, f.raw}]++
	}
	for _, f := range checkDocs(tree, func(name string) pathCheck {
		if _, exists := tree[name]; exists {
			return pathCheck{file: true}
		}
		if slices.Contains(edit.removed, name) {
			return pathCheck{missing: true}
		}
		return checkPath(root, name)
	}) {
		k := issue{f.source, f.target, f.fragment, f.raw}
		if known[k] == 0 {
			return true
		}
		known[k]--
	}
	return false
}

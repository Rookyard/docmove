package cli

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/Rookyard/docmove/internal/mkdocs"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/Rookyard/docmove/internal/linkpath"
	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/Rookyard/docmove/internal/preview"
	"github.com/Rookyard/docmove/internal/textedit"
	"github.com/Rookyard/docmove/internal/workspace"
	"github.com/yuin/goldmark/util"
)

const moveUsage = "Usage: docmove move [--root DIR] [--dry-run | --apply] [--redirects FILE.json] [--routes FILE.json [--routes-after FILE.json]] SOURCE DEST"

type fileMove struct {
	root, from, to, redirects, routeFile, routesAfter string
	apply                                             bool
}

func runMove(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && helpFlag(args[0]) {
		fmt.Fprintln(stdout, moveUsage)
		return 0
	}
	cmd, err := parseMove(args)
	if err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n\n%s\n", err, moveUsage)
		return 2
	}
	if err := cmd.run(stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n", err)
		return 1
	}
	return 0
}

func parseMove(args []string) (fileMove, error) {
	m := fileMove{root: "."}
	var paths []string
	var dry, positional, redirectsSet, routesSet, routesAfterSet bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case positional:
			paths = append(paths, arg)
		case arg == "--":
			positional = true
		case arg == "--dry-run":
			dry = true
		case arg == "--apply":
			m.apply = true
		case arg == "--redirects":
			i++
			if i == len(args) || redirectsSet {
				return m, errors.New("--redirects takes one JSON path")
			}
			m.redirects, redirectsSet = args[i], true
		case strings.HasPrefix(arg, "--redirects="):
			if redirectsSet {
				return m, errors.New("--redirects takes one JSON path")
			}
			m.redirects, redirectsSet = strings.TrimPrefix(arg, "--redirects="), true
		case arg == "--routes":
			i++
			if i == len(args) || routesSet {
				return m, errors.New("--routes takes one JSON path")
			}
			m.routeFile, routesSet = args[i], true
		case strings.HasPrefix(arg, "--routes="):
			if routesSet {
				return m, errors.New("--routes takes one JSON path")
			}
			m.routeFile, routesSet = strings.TrimPrefix(arg, "--routes="), true
		case arg == "--routes-after":
			i++
			if i == len(args) || routesAfterSet {
				return m, errors.New("--routes-after takes one JSON path")
			}
			m.routesAfter, routesAfterSet = args[i], true
		case strings.HasPrefix(arg, "--routes-after="):
			if routesAfterSet {
				return m, errors.New("--routes-after takes one JSON path")
			}
			m.routesAfter, routesAfterSet = strings.TrimPrefix(arg, "--routes-after="), true
		case arg == "--root":
			i++
			if i == len(args) {
				return m, errors.New("--root needs a directory")
			}
			m.root = args[i]
		case strings.HasPrefix(arg, "--root="):
			m.root = strings.TrimPrefix(arg, "--root=")
		case strings.HasPrefix(arg, "-"):
			return m, fmt.Errorf("unknown option %q", arg)
		default:
			paths = append(paths, arg)
		}
	}
	if m.root == "" {
		return m, errors.New("--root needs a directory")
	}
	if m.apply && dry {
		return m, errors.New("--dry-run and --apply cannot be used together")
	}
	if len(paths) != 2 || !movePath(paths[0]) || !movePath(paths[1]) {
		return m, errors.New("expected two relative paths inside the docs root")
	}
	m.from, m.to = paths[0], paths[1]
	if m.from == m.to || strings.HasPrefix(m.to, m.from+"/") {
		return m, errors.New("destination cannot be the source or inside it")
	}
	if redirectsSet {
		if !movePath(m.redirects) || !strings.EqualFold(path.Ext(m.redirects), ".json") {
			return m, errors.New("--redirects must be a relative JSON path inside the docs root")
		}
		for _, name := range paths {
			if m.redirects == name || strings.HasPrefix(m.redirects, name+"/") || strings.HasPrefix(name, m.redirects+"/") {
				return m, errors.New("--redirects path cannot overlap the source or destination")
			}
		}
	}
	if routesAfterSet && !routesSet {
		return m, errors.New("--routes-after requires --routes")
	}
	for _, config := range []struct {
		flag, name string
		set        bool
	}{
		{"--routes", m.routeFile, routesSet},
		{"--routes-after", m.routesAfter, routesAfterSet},
	} {
		if !config.set {
			continue
		}
		if !movePath(config.name) || !strings.EqualFold(path.Ext(config.name), ".json") {
			return m, fmt.Errorf("%s needs a relative JSON path inside the docs root", config.flag)
		}
		if m.rebase(config.name) != config.name || config.name == m.to || strings.HasPrefix(config.name, m.to+"/") || config.name == m.redirects {
			return m, fmt.Errorf("%s cannot overlap the source, destination, or redirect map", config.flag)
		}
	}
	return m, nil
}

func mdxPath(name string) bool {
	return strings.EqualFold(path.Ext(name), ".mdx")
}

func movePath(name string) bool {
	if name == "." || !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) ||
		strings.ContainsAny(name, "\\:") || strings.ContainsFunc(name, unicode.IsControl) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if workspace.SkipPath(part) {
			return false
		}
	}
	return true
}

func (m fileMove) rebase(name string) string {
	if name == m.from {
		return m.to
	}
	if rest, ok := strings.CutPrefix(name, m.from+"/"); ok {
		return m.to + "/" + rest
	}
	return name
}

type moveEntry struct {
	name string
	info fs.FileInfo
}

func moveEntries(root *os.Root, from string) ([]moveEntry, error) {
	info, err := workspace.Inspect(root, from)
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, fmt.Errorf("source %q does not exist", from)
	}
	var out []moveEntry
	err = fs.WalkDir(root.FS(), from, func(name string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !movePath(name) {
			return fmt.Errorf("cannot move ignored or invalid path %q", name)
		}
		info, err := root.Lstat(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("cannot move non-regular path %q", name)
		}
		if info.Mode().IsRegular() && mdxPath(name) {
			return fmt.Errorf("cannot move MDX file %q: MDX moves are not supported", name)
		}
		out = append(out, moveEntry{name, info})
		return nil
	})
	return out, err
}

func checkMoveConfigs(entries []moveEntry, to string) error {
	if mkdocs.IsConfig(path.Base(to)) {
		return fmt.Errorf("cannot move documentation to MkDocs config path %q", to)
	}
	for _, entry := range entries {
		if mkdocs.IsConfig(path.Base(entry.name)) {
			return fmt.Errorf("cannot move MkDocs config %q; move pages within the site instead", entry.name)
		}
	}
	return nil
}

func ancestorDirs(name string) []string {
	var dirs []string
	for dir := path.Dir(name); ; dir = path.Dir(dir) {
		dirs = append(dirs, dir)
		if dir == "." {
			return dirs
		}
	}
}

func (m fileMove) run(stdout, stderr io.Writer) error {
	base := filepath.Clean(m.root)
	info, err := os.Lstat(base)
	if err != nil {
		return fmt.Errorf("open docs root: %w", err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink docs root %q", m.root)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return fmt.Errorf("open docs root: %w", err)
	}
	defer root.Close()

	if err := workspace.CheckNew(root, m.to); err != nil {
		return err
	}
	entries, err := moveEntries(root, m.from)
	if err != nil {
		return err
	}
	if err := checkMoveConfigs(entries, m.to); err != nil {
		return err
	}
	if entries[0].info.Mode().IsRegular() {
		if mdxPath(m.to) {
			return fmt.Errorf("cannot move a file to MDX path %q: MDX moves are not supported", m.to)
		}
		if workspace.IsMarkdown(m.from) != workspace.IsMarkdown(m.to) {
			return errors.New("cannot change a file between Markdown and a non-Markdown extension")
		}
	}
	routes, err := readSiteRoutes(root, m.routeFile)
	if err != nil {
		return err
	}
	nextRoutes := routes
	if m.routesAfter != "" {
		nextRoutes, err = readSiteRoutes(root, m.routesAfter)
		if err != nil {
			return err
		}
	}
	before, err := workspace.ReadLinkDocs(root)
	if err != nil {
		return err
	}
	routeRewrites := movedRouteRewrites(routes, nextRoutes, m.rebase)
	after, warnings, routeConflicts := m.moveLinksWithRoutes(before, routes, nextRoutes, routeRewrites)
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	navBefore, navAfter, err := mkdocs.PlanNav(root, m.rebase, ancestorDirs(m.from)...)
	if err != nil {
		return err
	}
	for name, src := range navBefore {
		before[name] = src
	}
	for name, src := range navAfter {
		after[name] = src
	}

	if m.redirects != "" {
		change, err := m.planRedirects(root, entries)
		if err != nil {
			return err
		}
		if change != nil {
			if change.existing {
				before[m.redirects] = change.before
			}
			after[m.redirects] = change.after
		}
	}

	changed := preview.ChangedFiles(before, after)
	paths := make(editPaths)
	for _, entry := range entries {
		paths[entry.name] = pathCheck{missing: true}
		paths.add(m.rebase(entry.name), !entry.info.IsDir())
	}
	findings := append(editFindings(root, before, after, nil, m.rebase, paths, routes, nextRoutes), routeConflicts...)
	if !m.apply {
		fmt.Fprintf(stdout, "Rename %q → %q\n", m.from, m.to)
		if err := preview.WriteSummary(stdout, before, after, nil); err != nil {
			return err
		}
		a, b := make(map[string][]byte), make(map[string][]byte)
		for _, name := range changed {
			newName := m.rebase(name)
			if old, ok := before[name]; ok {
				a[newName] = old
			}
			b[newName] = after[name]
		}
		if err := preview.WriteDiff(stdout, a, b, preview.ChangedFiles(a, b)); err != nil {
			return err
		}
	}
	if err := reviewFindings(stdout, findings, m.apply, m.routeFile != "", true); err != nil || !m.apply {
		return err
	}
	if err := m.applyMove(root, entries, before, after, changed); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Moved %q to %q; updated %d file(s).\n", m.from, m.to, len(changed))
	return nil
}

func (m fileMove) moveLinksWithRoutes(files map[string][]byte, routes, nextRoutes siteRoutes, routeRewrites map[string]string) (map[string][]byte, []string, []checkFinding) {
	out := make(map[string][]byte)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)

	var warnings []string
	var conflicts []checkFinding
	for _, name := range names {
		src := files[name]
		var edits []textedit.Edit
		for _, l := range markdown.LinkSpansForPath(name, src) {
			if len(routes) != 0 {
				u, route := siteRouteLink(l.Target)
				if oldTarget, mapped := routes[route]; mapped {
					if to := routeRewrites[route]; to != "" {
						edits = append(edits, textedit.Edit{Start: l.Start, End: l.End, Text: l.Replacement(rewriteSiteRoute(u, to, l.Target))})
					} else if newTarget := nextRoutes[route]; newTarget != "" && newTarget != oldTarget && newTarget != m.rebase(oldTarget) {
						conflicts = append(conflicts, checkFinding{
							source: m.rebase(name), raw: l.Target, line: bytes.Count(src[:l.Start], []byte("\n")) + 1,
							err: fmt.Errorf("site route now points to %s instead of %s; supply one replacement URL", newTarget, m.rebase(oldTarget)),
						})
					}
					continue
				}
			}
			next, err := m.moveTarget(name, l.Target)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s:%d: %v", name, bytes.Count(src[:l.Start], []byte("\n"))+1, err))
			}
			if next != l.Target {
				edits = append(edits, textedit.Edit{Start: l.Start, End: l.End, Text: l.Replacement(next)})
			}
		}
		if len(edits) > 0 {
			out[name] = textedit.Apply(src, edits)
		}
	}
	return out, warnings, conflicts
}

func (m fileMove) moveTarget(from, raw string) (string, error) {
	value := string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations([]byte(raw)))))
	u, err := url.Parse(value)
	now := m.rebase(from)
	if err != nil {
		if now != from {
			return raw, fmt.Errorf("could not rebase %q", raw)
		}
		return raw, nil
	}
	oldTarget, _, _, ok := linkpath.Resolve(from, raw)
	if !ok || u.Path == "" {
		return raw, nil
	}
	target := m.rebase(oldTarget)
	if now == from && target == oldTarget {
		return raw, nil
	}
	rooted := strings.HasPrefix(u.Path, "/")
	rel := path.Clean(linkpath.Relative(path.Dir(now), target))
	if rooted {
		if target == oldTarget {
			return raw, nil
		}
		rel = target
	} else if rel == path.Clean(u.Path) {
		return raw, nil
	}

	parts := strings.Split(rel, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	next := strings.Join(parts, "/")
	if rooted {
		next = "/" + next
	} else if strings.Contains(parts[0], ":") {
		next = "./" + next
	}
	if strings.HasSuffix(u.Path, "/") && !strings.HasSuffix(next, "/") {
		next += "/"
	}
	if u.RawQuery != "" || u.ForceQuery {
		next += "?" + u.RawQuery
	}
	if strings.Contains(value, "#") {
		next += "#" + u.EscapedFragment()
	}
	return markdown.EscapeQuery(next), nil
}

func sameMoveEntry(was, now moveEntry) bool {
	return was.name == now.name && os.SameFile(was.info, now.info) &&
		was.info.Mode() == now.info.Mode() && was.info.Size() == now.info.Size() &&
		was.info.ModTime().Equal(now.info.ModTime())
}

func (m fileMove) applyMove(root *os.Root, entries []moveEntry, before, after map[string][]byte, changed []string) error {
	staged := make(map[string]string)
	defer func() {
		for _, temp := range staged {
			root.Remove(temp)
		}
	}()
	for _, name := range changed {
		var mode fs.FileMode = 0o644
		var err error
		dir := filepath.Dir(filepath.FromSlash(name))
		if old, found := before[name]; found {
			mode, err = workspace.Unchanged(root, name, old)
		} else if name != m.redirects {
			return fmt.Errorf("refusing to create unplanned file %q", name)
		} else if err = workspace.CheckNew(root, name); err == nil {
			err = root.MkdirAll(dir, 0o755)
		}
		if err != nil {
			return err
		}
		if m.rebase(name) == name {
			temp, err := workspace.Stage(root, dir, after[name], mode)
			if err != nil {
				return fmt.Errorf("prepare %q: %w", name, err)
			}
			staged[name] = temp
		}
	}
	if err := workspace.CheckNew(root, m.to); err != nil {
		return err
	}
	if err := root.MkdirAll(filepath.Dir(filepath.FromSlash(m.to)), 0o755); err != nil {
		return err
	}

	// Keep the source until all destinations and inbound link edits are in place.
	for _, entry := range entries {
		to := filepath.FromSlash(m.rebase(entry.name))
		info, err := workspace.Inspect(root, entry.name)
		if err != nil || info == nil || !sameMoveEntry(entry, moveEntry{entry.name, info}) {
			return fmt.Errorf("%q changed while preparing move; source was left in place", entry.name)
		}
		if entry.info.IsDir() {
			err = root.Mkdir(to, 0o700)
		} else {
			if original, seen := before[entry.name]; seen {
				if _, err := workspace.Unchanged(root, entry.name, original); err != nil {
					return err
				}
			}
			data, edit := after[entry.name]
			err = copyMoveFile(root, entry, to, data, edit)
		}
		if err != nil {
			return fmt.Errorf("write %q: %w (source was left in place; destination may be incomplete)", to, err)
		}
	}
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		if entry.info.IsDir() {
			if err := root.Chmod(filepath.FromSlash(m.rebase(entry.name)), entry.info.Mode().Perm()); err != nil {
				return fmt.Errorf("preserve directory permissions: %w (source was left in place)", err)
			}
		}
	}
	now, err := moveEntries(root, m.from)
	if err != nil || !slices.EqualFunc(entries, now, sameMoveEntry) {
		return errors.New("source changed while copying; both source and destination were left in place")
	}
	for _, name := range changed {
		temp, ok := staged[name]
		if !ok {
			continue
		}
		if old, found := before[name]; found {
			if _, err := workspace.Unchanged(root, name, old); err != nil {
				return fmt.Errorf("partial move; source and destination were left in place: %w", err)
			}
			if err := root.Rename(temp, filepath.FromSlash(name)); err != nil {
				return fmt.Errorf("partial move; source and destination were left in place: %w", err)
			}
			delete(staged, name)
		} else if err := root.Link(temp, filepath.FromSlash(name)); err != nil {
			return fmt.Errorf("partial move; could not create %q without overwriting; source and destination were left in place: %w", name, err)
		}
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if err := root.Remove(filepath.FromSlash(entries[i].name)); err != nil {
			return fmt.Errorf("destination is complete, but could not remove old path %q: %w", entries[i].name, err)
		}
	}
	return nil
}

func copyMoveFile(root *os.Root, entry moveEntry, to string, data []byte, edit bool) error {
	var reader io.Reader = bytes.NewReader(data)
	if !edit {
		from, err := root.Open(filepath.FromSlash(entry.name))
		if err != nil {
			return err
		}
		defer from.Close()
		info, err := from.Stat()
		if err != nil {
			return err
		}
		if !sameMoveEntry(entry, moveEntry{entry.name, info}) {
			return fmt.Errorf("%q changed while copying", entry.name)
		}
		reader = from
	}
	mode := entry.info.Mode().Perm()
	file, err := root.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err = io.Copy(file, reader); err == nil {
		err = file.Chmod(mode)
	}
	return errors.Join(err, file.Close())
}

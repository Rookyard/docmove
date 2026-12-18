package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"

	"github.com/Rookyard/docmove/internal/workspace"
)

type editPaths map[string]pathCheck

func (paths editPaths) add(name string, file bool) {
	paths[name] = pathCheck{file: file}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		paths[dir] = pathCheck{}
	}
}

func editFindings(root *os.Root, before, after map[string][]byte, deleted []string, rebase func(string) string, paths editPaths, oldRoutes, newRoutes siteRoutes) []checkFinding {
	if paths == nil {
		paths = make(editPaths)
	}
	oldDocs, newDocs, oldLocations := make(map[string][]byte), make(map[string][]byte), make(map[string][]byte)
	for name, src := range before {
		if workspace.LinkDocPath(name) {
			oldDocs[name] = src
		}
		if !slices.Contains(deleted, name) && workspace.LinkDocPath(name) {
			newDocs[rebase(name)] = src
		}
	}
	for _, name := range deleted {
		paths[name] = pathCheck{missing: true}
	}
	for name, src := range after {
		next := rebase(name)
		if workspace.LinkDocPath(next) {
			newDocs[next] = src
		}
		if _, existed := before[name]; !existed {
			paths.add(next, true)
		}
	}
	disk := func(name string) pathCheck { return checkPath(root, name) }
	old := checkDocsWithRoutes(oldDocs, disk, oldRoutes)
	routeRewrites := movedRouteRewrites(oldRoutes, newRoutes, rebase)
	for name, src := range oldDocs {
		oldLocations[rebase(name)] = src
	}
	for i := range old {
		old[i].source = rebase(old[i].source)
		next := rebase(old[i].target)
		if len(oldRoutes) != 0 {
			_, route := siteRouteLink(old[i].raw)
			if _, mapped := oldRoutes[route]; mapped && newRoutes[route] != next && routeRewrites[route] == "" {
				continue
			}
		}
		old[i].target = next
	}
	next := checkDocsWithRoutes(newDocs, func(name string) pathCheck {
		if state, ok := paths[name]; ok {
			return state
		}
		return disk(name)
	}, trackRemovedRoutes(oldRoutes, newRoutes))
	return newCheckFindings(old, next, oldLocations, newDocs)
}

func samePath(name string) string { return name }

func reviewEdit(out io.Writer, root *os.Root, before, after map[string][]byte, deleted []string, apply bool) error {
	findings := editFindings(root, before, after, deleted, samePath, nil, nil, nil)
	return reviewFindings(out, findings, apply, false)
}

func reviewFindings(out io.Writer, findings []checkFinding, apply, mappedRoutes bool, mdxLinks ...bool) error {
	if len(findings) == 0 {
		if !apply {
			scope := "Generated site routes are not checked."
			if mappedRoutes {
				scope = "Mapped site routes were checked; unmapped routes are not verified."
			}
			mdxScope := "MDX is not checked."
			if len(mdxLinks) > 0 && mdxLinks[0] {
				mdxScope = "Only supported Markdown links in MDX are checked; run your site build."
			}
			_, err := fmt.Fprintln(out, "Link check: no new problems in supported local links.", scope, mdxScope)
			return err
		}
		return nil
	}
	if _, err := fmt.Fprintf(out, "Link check: this edit introduces %d problem(s):\n", len(findings)); err != nil {
		return err
	}
	for _, finding := range findings {
		if _, err := fmt.Fprintln(out, finding); err != nil {
			return err
		}
	}
	return errors.New("the proposed edit would introduce local link problems; no files were changed")
}

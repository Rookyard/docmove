package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Rookyard/docmove/internal/linkpath"
	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/Rookyard/docmove/internal/workspace"
	"github.com/yuin/goldmark/util"
)

type siteRoutes map[string]string

func readSiteRoutes(root *os.Root, name string) (siteRoutes, error) {
	if name == "" {
		return nil, nil
	}
	if !movePath(name) || !strings.EqualFold(path.Ext(name), ".json") {
		return nil, errors.New("--routes needs a relative JSON path inside the docs root")
	}
	info, err := workspace.Inspect(root, name)
	if err != nil {
		return nil, err
	}
	if info == nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("route map %q must be an existing regular file", name)
	}
	data, err := root.ReadFile(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	return parseSiteRoutes(name, data)
}

func parseSiteRoutes(name string, data []byte) (siteRoutes, error) {
	routes, err := decodeSiteRoutes(data)
	if err != nil {
		return nil, fmt.Errorf("route map %q: %w", name, err)
	}
	return routes, nil
}

func decodeSiteRoutes(data []byte) (siteRoutes, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("expected UTF-8 JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return nil, errors.New("expected a JSON object mapping URL paths to Markdown files")
	}
	routes := make(siteRoutes)
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, err
		}
		value := key.(string)
		u, err := url.Parse(value)
		if err != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(value, "#") || routeKey(u) == "" {
			return nil, fmt.Errorf("invalid URL path %q", value)
		}
		var target string
		if err := d.Decode(&target); err != nil {
			return nil, fmt.Errorf("%q: %w", value, err)
		}
		if !movePath(target) || !workspace.IsMarkdown(target) {
			return nil, fmt.Errorf("%q: expected a repository-relative Markdown file, got %q", value, target)
		}
		route := routeKey(u)
		if _, exists := routes[route]; exists {
			return nil, fmt.Errorf("duplicate URL path %q", value)
		}
		routes[route] = target
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after route map")
	}
	return routes, nil
}

func routeKey(u *url.URL) string {
	if u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") ||
		strings.Contains(u.Path, "//") || strings.ContainsAny(u.Path, "\\\x00") {
		return ""
	}
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return ""
	}
	if u.Path != "/" && strings.TrimSuffix(u.Path, "/") != path.Clean(u.Path) {
		return ""
	}
	return u.Path
}

func siteRouteLink(raw string) (*url.URL, string) {
	value := string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations([]byte(raw)))))
	if !strings.HasPrefix(value, "/") {
		return nil, ""
	}
	u, err := url.Parse(value)
	if err != nil {
		return nil, ""
	}
	return u, routeKey(u)
}

func (routes siteRoutes) mapped(raw string) (string, bool) {
	if len(routes) == 0 {
		return "", false
	}
	_, key := siteRouteLink(raw)
	target, ok := routes[key]
	return target, ok
}

func movedRouteRewrites(before, after siteRoutes, rebase func(string) string) map[string]string {
	if len(before) == 0 || len(after) == 0 {
		return nil
	}
	unique := make(map[string]string, len(after))
	for route, target := range after {
		if _, found := unique[target]; found {
			unique[target] = ""
		} else {
			unique[target] = route
		}
	}
	rewrite := make(map[string]string)
	for route, target := range before {
		moved := rebase(target)
		if next := unique[moved]; moved != target && after[route] != moved && next != "" {
			rewrite[route] = next
		}
	}
	return rewrite
}

func rewriteSiteRoute(u *url.URL, route, raw string) string {
	next := &url.URL{
		Path: route, RawQuery: u.RawQuery, ForceQuery: u.ForceQuery,
		Fragment: u.Fragment, RawFragment: u.RawFragment,
	}
	value := next.String()
	if u.Fragment == "" && strings.HasSuffix(raw, "#") {
		value += "#"
	}
	return markdown.EscapeQuery(value)
}

func (routes siteRoutes) resolve(source, raw string) (target, fragment string, dir, ok bool) {
	target, fragment, dir, ok = linkpath.Resolve(source, raw)
	if mapped, found := routes.mapped(raw); found {
		return mapped, fragment, false, true
	}
	return target, fragment, dir, ok
}

func trackRemovedRoutes(before, after siteRoutes) siteRoutes {
	var added bool
	for route := range before {
		if _, ok := after[route]; ok {
			continue
		}
		if !added {
			after = maps.Clone(after)
			if after == nil {
				after = make(siteRoutes)
			}
			added = true
		}
		after[route] = ""
	}
	return after
}

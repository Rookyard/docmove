package linkpath

import (
	"io/fs"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/util"
)

func Resolve(from, raw string) (target, fragment string, dir, ok bool) {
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

var sourceLines = regexp.MustCompile(`^L[0-9]+(?:-L[0-9]+)?$`)

func Relative(dir, file string) string {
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

package cli

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/Rookyard/docmove/internal/workspace"
	"github.com/yuin/goldmark/util"
)

func printOutgoingRefs(out io.Writer, root *os.Root, source string, routes siteRoutes) error {
	info, err := workspace.Inspect(root, source)
	if err != nil {
		return fmt.Errorf("read source %q: %w", source, err)
	}
	if info == nil || !info.Mode().IsRegular() {
		return fmt.Errorf("source %q must be an existing regular file", source)
	}
	src, err := root.ReadFile(filepath.FromSlash(source))
	if err != nil {
		return fmt.Errorf("read source %q: %w", source, err)
	}
	files := map[string]*refTarget{source: {info: info, src: src}}
	links, partial := markdown.DocumentLinks(source, src)
	line, offset, count := 1, 0, 0
	for _, link := range links {
		line += bytes.Count(src[offset:link.Start], []byte("\n"))
		offset = link.Start
		if link.Reference && strings.HasPrefix(link.Label, "^") {
			continue
		}
		count++
		name, fragment, dir, ok := routes.resolve(source, link.Target)
		value := string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations([]byte(link.Target)))))
		u, parseErr := url.Parse(value)
		var result string
		switch {
		case !ok && parseErr == nil && (u.IsAbs() || u.Host != ""):
			result = "external; not checked"
		case !ok:
			result = "unsupported target; not checked"
		default:
			dest := files[name]
			if dest == nil {
				dest = new(refTarget)
				if name == "." {
					dest.info, dest.err = root.Stat(".")
				} else {
					dest.info, dest.err = workspace.Inspect(root, name)
				}
				files[name] = dest
			}
			display := name
			if fragment != "" {
				display += "#" + fragment
			}
			result = fmt.Sprintf("-> %q (%s)", display, dest.status(root, name, fragment, dir, parseErr == nil && u.Fragment != ""))
		}
		if _, err := fmt.Fprintf(out, "%s:%d: %q %s\n", source, line, link.Target, result); err != nil {
			return err
		}
	}
	if count == 0 {
		if _, err := fmt.Fprintf(out, "No supported outgoing references found in %q.\n", source); err != nil {
			return err
		}
	}
	if partial {
		_, err = fmt.Fprintln(out, "Some MDX content was not scanned.")
	}
	return err
}

type refTarget struct {
	info    fs.FileInfo
	src     []byte
	anchors map[string]bool
	err     error
}

func (dest *refTarget) status(root *os.Root, name, fragment string, dir, hasFragment bool) string {
	switch {
	case dest.err != nil:
		return fmt.Sprintf("not verified: %v", dest.err)
	case dest.info == nil:
		return "missing local path"
	case dir && !dest.info.IsDir():
		return "expected a directory"
	case !dest.info.Mode().IsRegular() && !dest.info.IsDir():
		return "not verified: not a regular file or directory"
	case !hasFragment:
		return "local path found"
	case fragment == "" || !workspace.DocPath(name) || !dest.info.Mode().IsRegular():
		return "local path found; fragment not checked"
	}
	if dest.anchors == nil {
		if dest.src == nil {
			dest.src, dest.err = root.ReadFile(filepath.FromSlash(name))
			if dest.err != nil {
				return fmt.Sprintf("not verified: %v", dest.err)
			}
		}
		dest.anchors = markdown.AnchorIDs(dest.src)
	}
	if !dest.anchors[fragment] {
		return "missing heading"
	}
	return "heading found"
}

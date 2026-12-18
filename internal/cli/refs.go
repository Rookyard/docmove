package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/Rookyard/docmove/internal/workspace"
)

const refsUsage = "Usage: docmove refs [--root DIR] [--routes FILE.json] FILE[#heading] | DIR/\n" +
	"       docmove refs [--root DIR] [--routes FILE.json] --outgoing FILE\n"

func runRefs(args []string, stdout, stderr io.Writer) int {
	var dir, routeFile string
	var outgoing bool
	flags := flag.NewFlagSet("refs", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&dir, "root", ".", "directory containing the docs")
	flags.StringVar(&routeFile, "routes", "", "map of published URL paths to Markdown files")
	flags.BoolVar(&outgoing, "outgoing", false, "inspect links from one Markdown or MDX file")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, refsUsage)
			return 0
		}
		fmt.Fprintf(stderr, "docmove: %v\n%s", err, refsUsage)
		return 2
	}
	if flags.NArg() != 1 || dir == "" {
		fmt.Fprintf(stderr, "docmove: expected one workspace-relative file, file#heading, or directory ending in /\n%s", refsUsage)
		return 2
	}
	selector, err := refsSelector(flags.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n%s", err, refsUsage)
		return 2
	}
	if outgoing && (selector.folder || selector.fragment != "" || !workspace.LinkDocPath(selector.name)) {
		fmt.Fprintf(stderr, "docmove: --outgoing requires one Markdown or MDX file, without a heading\n%s", refsUsage)
		return 2
	}
	if err := listRefs(filepath.Clean(dir), selector, routeFile, outgoing, stdout); err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n", err)
		return 1
	}
	return 0
}

type refSelector struct {
	name     string
	fragment string
	folder   bool
}

func refsSelector(raw string) (refSelector, error) {
	name, fragment, hasFragment := strings.Cut(raw, "#")
	for strings.HasPrefix(name, "./") {
		name = strings.TrimPrefix(name, "./")
	}
	folder := strings.HasSuffix(name, "/")
	name = strings.TrimSuffix(name, "/")
	if !movePath(name) {
		return refSelector{}, fmt.Errorf("expected a workspace-relative path, got %q", name)
	}
	if hasFragment {
		if folder {
			return refSelector{}, errors.New("a directory selector cannot have a heading")
		}
		if fragment == "" {
			return refSelector{}, errors.New("expected a heading after #")
		}
		var err error
		fragment, err = url.PathUnescape(fragment)
		if err != nil {
			return refSelector{}, fmt.Errorf("invalid heading fragment: %w", err)
		}
	}
	return refSelector{name: name, fragment: fragment, folder: folder}, nil
}

func (selector refSelector) matches(name, fragment string) bool {
	if selector.folder {
		return name == selector.name || strings.HasPrefix(name, selector.name+"/")
	}
	return name == selector.name && (selector.fragment == "" || fragment == selector.fragment)
}

func (selector refSelector) String() string {
	if selector.folder {
		return selector.name + "/"
	}
	if selector.fragment != "" {
		return selector.name + "#" + selector.fragment
	}
	return selector.name
}

func listRefs(dir string, selector refSelector, routeFile string, outgoing bool, out io.Writer) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("open docs root: %w", err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink docs root %q", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open docs root: %w", err)
	}
	defer root.Close()

	routes, err := readSiteRoutes(root, routeFile)
	if err != nil {
		return err
	}
	if outgoing {
		return printOutgoingRefs(out, root, selector.name, routes)
	}
	docs, err := workspace.ReadLinkDocs(root)
	if err != nil {
		return fmt.Errorf("scan Markdown: %w", err)
	}
	if len(docs) == 0 {
		return errors.New("no documentation files scanned; check --root")
	}
	return printRefs(out, docs, selector, func(source, raw string, _ bool) (string, string, bool) {
		name, anchor, _, ok := routes.resolve(source, raw)
		return name, anchor, ok
	})
}

func printRefs(out io.Writer, docs map[string][]byte, selector refSelector, resolve func(source, raw string, html bool) (string, string, bool)) error {
	found := false
	for _, source := range slices.Sorted(maps.Keys(docs)) {
		src := docs[source]
		line, offset := 1, 0
		for _, link := range markdown.LinkSpansForPath(source, src) {
			line += bytes.Count(src[offset:link.Start], []byte("\n"))
			offset = link.Start
			if link.Reference && strings.HasPrefix(link.Label, "^") {
				continue
			}
			name, anchor, ok := resolve(source, link.Target, link.IsHTML())
			if !ok || !selector.matches(name, anchor) {
				continue
			}
			if _, err := fmt.Fprintf(out, "%s:%d: %q\n", source, line, link.Target); err != nil {
				return err
			}
			found = true
		}
	}
	if !found {
		_, err := fmt.Fprintf(out, "No incoming references to %q in scanned Markdown.\n", selector.String())
		return err
	}
	return nil
}

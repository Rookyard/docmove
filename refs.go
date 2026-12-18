package main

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
)

const refsUsage = "Usage: docmove refs [--root DIR] [--routes FILE.json] FILE[#heading]\n"

func runRefs(args []string, stdout, stderr io.Writer) int {
	var dir, routeFile string
	flags := flag.NewFlagSet("refs", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&dir, "root", ".", "directory containing the docs")
	flags.StringVar(&routeFile, "routes", "", "map of published URL paths to Markdown files")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, refsUsage)
			return 0
		}
		fmt.Fprintf(stderr, "docmove: %v\n%s", err, refsUsage)
		return 2
	}
	if flags.NArg() != 1 || dir == "" {
		fmt.Fprintf(stderr, "docmove: expected one workspace-relative file or file#heading\n%s", refsUsage)
		return 2
	}
	name, fragment, err := refsSelector(flags.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n%s", err, refsUsage)
		return 2
	}
	if err := listRefs(filepath.Clean(dir), name, fragment, routeFile, stdout); err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n", err)
		return 1
	}
	return 0
}

func refsSelector(raw string) (name, fragment string, err error) {
	name, fragment, hasFragment := strings.Cut(raw, "#")
	if !movePath(name) {
		return "", "", fmt.Errorf("expected a workspace-relative path, got %q", name)
	}
	if hasFragment {
		if fragment == "" {
			return "", "", errors.New("expected a heading after #")
		}
		fragment, err = url.PathUnescape(fragment)
		if err != nil {
			return "", "", fmt.Errorf("invalid heading fragment: %w", err)
		}
	}
	return name, fragment, nil
}

func listRefs(dir, target, fragment, routeFile string, out io.Writer) error {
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
	docs, err := readDocs(root)
	if err != nil {
		return fmt.Errorf("scan Markdown: %w", err)
	}
	return printRefs(out, docs, target, fragment, func(source, raw string, _ bool) (string, string, bool) {
		name, anchor, _, ok := routes.resolve(source, raw)
		return name, anchor, ok
	})
}

func printRefs(out io.Writer, docs map[string][]byte, target, fragment string, resolve func(source, raw string, html bool) (string, string, bool)) error {
	found := false
	for _, source := range slices.Sorted(maps.Keys(docs)) {
		src := docs[source]
		line, offset := 1, 0
		for _, link := range markdown.LinkSpans(src) {
			line += bytes.Count(src[offset:link.Start], []byte("\n"))
			offset = link.Start
			if link.Reference && strings.HasPrefix(link.Label, "^") {
				continue
			}
			name, anchor, ok := resolve(source, link.Target, link.IsHTML())
			if !ok || name != target || (fragment != "" && anchor != fragment) {
				continue
			}
			if _, err := fmt.Fprintf(out, "%s:%d: %q\n", source, line, link.Target); err != nil {
				return err
			}
			found = true
		}
	}
	if !found {
		if fragment != "" {
			target += "#" + fragment
		}
		_, err := fmt.Fprintf(out, "No incoming references to %q in scanned Markdown.\n", target)
		return err
	}
	return nil
}

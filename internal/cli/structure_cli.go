package cli

import (
	"errors"
	"fmt"
	"github.com/Rookyard/docmove/internal/mkdocs"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Rookyard/docmove/internal/preview"
	"github.com/Rookyard/docmove/internal/rewrite"
	"github.com/Rookyard/docmove/internal/workspace"
)

func takeAutoFlag(args []string) ([]string, bool) {
	var opts []string
	found := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			return append(opts, args[i:]...), found
		case "--auto":
			found = true
		case "--root":
			opts = append(opts, args[i])
			if i+1 < len(args) {
				i++
				opts = append(opts, args[i])
			}
		default:
			opts = append(opts, args[i])
		}
	}
	return opts, found
}

func distinctDocs(names []string) error {
	seen := make(map[string]bool)
	for _, name := range names {
		if !workspace.DocPath(name) {
			return fmt.Errorf("expected a relative Markdown path inside the docs root, got %q", name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("source and destination paths must be distinct (repeated %q)", name)
		}
		seen[key] = true
	}
	return nil
}

func (cmd command) rearrange(root *os.Root, stdout, stderr io.Writer) error {
	deleted := cmd.sources
	sources := deleted
	if cmd.verb == "relocate" {
		sources = []string{cmd.source}
	}
	for _, name := range sources {
		info, err := workspace.Inspect(root, name)
		if err != nil {
			return err
		}
		if info == nil || !info.Mode().IsRegular() {
			return fmt.Errorf("source %q is not a regular file", name)
		}
	}
	target, err := workspace.Inspect(root, cmd.dest)
	if err != nil {
		return err
	}
	if target == nil && cmd.verb == "relocate" || target != nil && !target.Mode().IsRegular() {
		return fmt.Errorf("destination %q is not a regular Markdown file", cmd.dest)
	}
	before, err := workspace.ReadDocs(root)
	if err != nil {
		return err
	}
	var after map[string][]byte
	var warnings []string
	if cmd.verb == "merge" {
		if err := checkStructuralDeletes(root, deleted); err != nil {
			return err
		}
		after, warnings, err = rewrite.Merge(before, sources, cmd.dest)
	} else {
		after, warnings, err = rewrite.Relocate(before, cmd.source, cmd.slug, cmd.dest)
	}
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	if !cmd.apply {
		if err := previewStructuralChanges(stdout, before, after, deleted); err != nil {
			return err
		}
	}
	if err := reviewEdit(stdout, root, before, after, deleted, cmd.apply); err != nil || !cmd.apply {
		return err
	}
	if err := applyStructuralChanges(root, before, after, deleted); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Updated %d file(s), removed %d.\n", len(preview.ChangedFiles(before, after)), len(deleted))
	return err
}

func checkStructuralDeletes(root *os.Root, deleted []string) error {
	if len(deleted) == 0 {
		return nil
	}
	_, changed, err := mkdocs.PlanNav(root, func(path string) string {
		if slices.Contains(deleted, path) {
			return path + ".merged"
		}
		return path
	})
	if err != nil {
		return err
	}
	if len(changed) > 0 {
		return errors.New("a source file is listed in MkDocs navigation; update nav first, then rerun merge")
	}
	return nil
}

func previewStructuralChanges(stdout io.Writer, before, after map[string][]byte, deleted []string) error {
	changed := append(preview.ChangedFiles(before, after), deleted...)
	slices.Sort(changed)
	if err := preview.WriteSummary(stdout, before, after, deleted); err != nil {
		return err
	}
	return preview.WriteDiff(stdout, before, after, changed)
}

func applyStructuralChanges(root *os.Root, before, after map[string][]byte, deleted []string) error {
	if err := checkStructuralDeletes(root, deleted); err != nil {
		return err
	}
	for _, name := range deleted {
		if !workspace.DocPath(name) {
			return fmt.Errorf("invalid merged source path %q", name)
		}
		original, existed := before[name]
		if _, remains := after[name]; !existed || remains {
			return fmt.Errorf("invalid merged source change %q", name)
		}
		if _, err := workspace.Unchanged(root, name, original); err != nil {
			return err
		}
	}

	newFiles := make(map[string]string)
	for name := range after {
		if _, exists := before[name]; !exists {
			if len(deleted) == 0 || len(newFiles) != 0 {
				return fmt.Errorf("unexpected new file %q", name)
			}
			newFiles[name] = deleted[0]
		}
	}
	if err := applyReviewed(root, before, after, preview.ChangedFiles(before, after), newFiles); err != nil {
		return err
	}
	// Keep the originals until their combined content and new links are installed.
	for _, name := range deleted {
		if _, err := workspace.Unchanged(root, name, before[name]); err != nil {
			return fmt.Errorf("partially applied merge, retained source %q: %w", name, err)
		}
		if err := root.Remove(filepath.FromSlash(name)); err != nil {
			return fmt.Errorf("partially applied merge, could not remove %q: %w", name, err)
		}
	}
	return nil
}

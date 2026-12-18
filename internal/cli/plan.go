package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Rookyard/docmove/internal/preview"
	"github.com/Rookyard/docmove/internal/rewrite"
	"github.com/Rookyard/docmove/internal/workspace"
)

const planUsage = `Usage: docmove plan [--root DIR]
       docmove plan [--root DIR] --file PLAN.json [--apply]

Generate a local JSON plan, or preview selected moves from an existing plan.
Set "enabled": false to skip a move. Documents change only with --apply.
`

func runPlan(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && helpFlag(args[0]) {
		fmt.Fprint(stdout, planUsage)
		return 0
	}
	flags := flag.NewFlagSet("plan", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, planUsage) }
	rootName := flags.String("root", ".", "project root")
	planName := flags.String("file", "", "reviewed plan file")
	commit := flags.Bool("apply", false, "write the selected moves")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *rootName == "" || *commit && *planName == "" {
		flags.Usage()
		return 2
	}
	if err := runReviewedPlan(*rootName, *planName, *commit, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, "docmove:", err)
		return 1
	}
	return 0
}

func runReviewedPlan(rootName, planName string, commit bool, stdout, stderr io.Writer) error {
	rootName = filepath.Clean(rootName)
	info, err := os.Lstat(rootName)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("project root must be a directory and not a symlink: %q", rootName)
	}
	root, err := os.OpenRoot(rootName)
	if err != nil {
		return err
	}
	defer root.Close()
	before, err := workspace.ReadDocs(root)
	if err != nil {
		return err
	}
	tree := make(map[string][]byte, len(before))
	for name, data := range before {
		tree[name] = data
	}
	newPath := func(path string) error { return workspace.CheckNew(root, path) }

	if planName == "" {
		proposal := refactorPlan{Version: planVersion, Snapshot: planSnapshot(before), Moves: []planEntry{}}
		for len(proposal.Moves) < maxPlanMoves {
			move, _ := chooseRefactor(tree, newPath, rewrite.Extract)
			if move == nil {
				break
			}
			proposal.Moves = append(proposal.Moves, planEntry{
				Source: move.source, Heading: move.slug, Destination: move.dest,
				Reason: move.reason, Enabled: true,
			})
			for name, data := range move.after {
				tree[name] = data
			}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(proposal)
	}

	f, err := os.Open(planName)
	if err != nil {
		return err
	}
	defer f.Close()
	proposal, err := readPlan(f)
	if err != nil {
		return err
	}
	if proposal.Snapshot != planSnapshot(before) {
		return errors.New("the Markdown files changed since this plan was generated; generate a new plan")
	}
	destinations := make(map[string]string)
	for _, step := range proposal.Moves {
		if !step.Enabled {
			continue
		}
		move, reason := chooseRefactorTarget(tree, newPath, rewrite.Extract, &step)
		if move == nil {
			return fmt.Errorf("cannot replay %s#%s → %s: %s", step.Source, step.Heading, step.Destination, reason)
		}
		destinations[move.dest] = move.source
		for name, data := range move.after {
			tree[name] = data
		}
	}
	changed := preview.ChangedFiles(before, tree)
	if len(changed) == 0 {
		fmt.Fprintln(stderr, "No moves selected.")
		return nil
	}
	if !commit {
		if err := preview.WriteSummary(stdout, before, tree, nil); err != nil {
			return err
		}
		if err := preview.WriteDiff(stdout, before, tree, changed); err != nil {
			return err
		}
	}
	if err := reviewEdit(stdout, root, before, tree, nil, commit); err != nil || !commit {
		return err
	}
	if err := applyReviewed(root, before, tree, changed, destinations); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Applied %d move(s); updated %d file(s).\n", len(destinations), len(changed))
	return err
}

func applyReviewed(root *os.Root, before, after map[string][]byte, changed []string, destinations map[string]string) error {
	return applyReviewedWithRename(root, before, after, changed, destinations, root.Rename)
}

func applyReviewedWithRename(root *os.Root, before, after map[string][]byte, changed []string, destinations map[string]string, rename func(string, string) error) error {
	modes := make(map[string]fs.FileMode, len(changed))
	for _, path := range changed {
		if !workspace.DocPath(path) {
			return fmt.Errorf("invalid plan path %q", path)
		}
		source, newFile := destinations[path]
		if newFile {
			if err := workspace.CheckNew(root, path); err != nil {
				return err
			}
		} else {
			source = path
		}
		original, recorded := before[source]
		if !recorded {
			return fmt.Errorf("plan is missing the original for %q", path)
		}
		mode, err := workspace.Unchanged(root, source, original)
		if err != nil {
			return err
		}
		modes[path] = mode
	}

	staged := make(map[string]reviewedWrite, len(changed))
	defer func() {
		for _, write := range staged {
			if write.next != "" {
				_ = root.Remove(write.next)
			}
			if write.backup != "" {
				_ = root.Remove(write.backup)
			}
		}
	}()
	for _, path := range changed {
		dir := filepath.Dir(filepath.FromSlash(path))
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		temp, err := workspace.Stage(root, dir, after[path], modes[path])
		if err != nil {
			return err
		}
		write := reviewedWrite{next: temp}
		staged[path] = write
		write.info, err = root.Lstat(temp)
		if err != nil {
			return fmt.Errorf("inspect staged %q: %w", path, err)
		}
		if _, newFile := destinations[path]; !newFile {
			write.backup, err = workspace.Stage(root, dir, before[path], modes[path])
			if err != nil {
				return fmt.Errorf("prepare recovery copy for %q: %w", path, err)
			}
		}
		staged[path] = write
	}
	for _, path := range changed {
		if _, newFile := destinations[path]; newFile {
			if err := workspace.CheckNew(root, path); err != nil {
				return err
			}
		} else if _, err := workspace.Unchanged(root, path, before[path]); err != nil {
			return err
		}
	}

	var applied []string
	fail := func(cause error) error {
		return recoverReviewed(root, applied, staged, after, cause)
	}
	for _, path := range changed {
		if _, newFile := destinations[path]; !newFile {
			continue
		}
		if err := root.Link(staged[path].next, filepath.FromSlash(path)); err != nil {
			return fail(fmt.Errorf("create %q without overwriting: %w", path, err))
		}
		applied = append(applied, path)
	}
	for _, path := range changed {
		if _, newFile := destinations[path]; newFile {
			continue
		}
		if _, err := workspace.Unchanged(root, path, before[path]); err != nil {
			return fail(err)
		}
		write := staged[path]
		if err := rename(write.next, filepath.FromSlash(path)); err != nil {
			return fail(fmt.Errorf("replace %q: %w", path, err))
		}
		write.next = ""
		staged[path] = write
		applied = append(applied, path)
	}
	return nil
}

type reviewedWrite struct {
	next, backup string
	info         fs.FileInfo
}

func recoverReviewed(root *os.Root, applied []string, staged map[string]reviewedWrite, after map[string][]byte, cause error) error {
	if len(applied) == 0 {
		return cause
	}
	var problems []error
	for i := len(applied) - 1; i >= 0; i-- {
		path := applied[i]
		write := staged[path]
		if err := recoverReviewedFile(root, path, write, after[path]); err != nil {
			problems = append(problems, fmt.Errorf("%q: %w", path, err))
		}
	}
	if len(problems) != 0 {
		return fmt.Errorf("apply failed: %w; recovery incomplete, inspect your working tree: %w", cause, errors.Join(problems...))
	}
	return fmt.Errorf("apply failed; rolled back published file changes: %w", cause)
}

func recoverReviewedFile(root *os.Root, path string, write reviewedWrite, expected []byte) error {
	target := filepath.FromSlash(path)
	info, err := root.Lstat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !os.SameFile(info, write.info) || info.Mode() != write.info.Mode() {
		return errors.New("file changed during apply; left untouched")
	}
	data, err := root.ReadFile(target)
	if err != nil {
		return err
	}
	current, err := root.Lstat(target)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, expected) || !os.SameFile(info, current) || info.Mode() != current.Mode() || !info.ModTime().Equal(current.ModTime()) {
		return errors.New("file changed during apply; left untouched")
	}
	if write.backup != "" {
		return root.Rename(write.backup, target)
	}
	return root.Remove(target)
}

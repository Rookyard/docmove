package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
	before, err := readDocs(root)
	if err != nil {
		return err
	}
	tree := make(map[string][]byte, len(before))
	for name, data := range before {
		tree[name] = data
	}
	newPath := func(path string) error { return checkNew(root, path) }

	if planName == "" {
		proposal := refactorPlan{Version: planVersion, Snapshot: planSnapshot(before), Moves: []planEntry{}}
		for len(proposal.Moves) < maxPlanMoves {
			move, _ := chooseRefactor(tree, newPath, extract)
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
		oneTarget := func(path string) error {
			if path != step.Destination {
				return errors.New("not the requested destination")
			}
			return newPath(path)
		}
		move, reason := chooseRefactor(tree, oneTarget, extract)
		if move == nil || move.source != step.Source || move.slug != step.Heading {
			return fmt.Errorf("cannot replay %s#%s → %s: %s", step.Source, step.Heading, step.Destination, reason)
		}
		destinations[move.dest] = move.source
		for name, data := range move.after {
			tree[name] = data
		}
	}
	changed := changedFiles(before, tree)
	if len(changed) == 0 {
		fmt.Fprintln(stderr, "No moves selected.")
		return nil
	}
	if !commit {
		if err := previewSummary(stdout, before, tree, nil); err != nil {
			return err
		}
		if err := preview(stdout, before, tree, changed); err != nil {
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
	modes := make(map[string]fs.FileMode, len(changed))
	for _, path := range changed {
		if !docPath(path) {
			return fmt.Errorf("invalid plan path %q", path)
		}
		source, newFile := destinations[path]
		if newFile {
			if err := checkNew(root, path); err != nil {
				return err
			}
		} else {
			source = path
		}
		original, recorded := before[source]
		if !recorded {
			return fmt.Errorf("plan is missing the original for %q", path)
		}
		mode, err := unchanged(root, source, original)
		if err != nil {
			return err
		}
		modes[path] = mode
	}

	staged := make(map[string]string, len(changed))
	defer func() {
		for _, temp := range staged {
			_ = root.Remove(temp)
		}
	}()
	for _, path := range changed {
		dir := filepath.Dir(filepath.FromSlash(path))
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		temp, err := stage(root, dir, after[path], modes[path])
		if err != nil {
			return err
		}
		staged[path] = temp
	}
	for _, path := range changed {
		if _, newFile := destinations[path]; newFile {
			if err := checkNew(root, path); err != nil {
				return err
			}
		} else if _, err := unchanged(root, path, before[path]); err != nil {
			return err
		}
	}

	var created []string
	for _, path := range changed {
		if _, newFile := destinations[path]; !newFile {
			continue
		}
		if err := root.Link(staged[path], filepath.FromSlash(path)); err != nil {
			var cleanup error
			for _, previous := range created {
				target := filepath.FromSlash(previous)
				now, e := root.Lstat(target)
				tmp, te := root.Lstat(staged[previous])
				if e == nil && te == nil && os.SameFile(now, tmp) {
					cleanup = errors.Join(cleanup, root.Remove(target))
				}
			}
			return errors.Join(fmt.Errorf("create %q without overwriting: %w", path, err), cleanup)
		}
		created = append(created, path)
	}
	for _, path := range changed {
		if _, newFile := destinations[path]; newFile {
			continue
		}
		if _, err := unchanged(root, path, before[path]); err != nil {
			return fmt.Errorf("partially applied plan (created %s): %w", strings.Join(created, ", "), err)
		}
		if err := root.Rename(staged[path], filepath.FromSlash(path)); err != nil {
			return fmt.Errorf("partially applied plan (created %s): %w", strings.Join(created, ", "), err)
		}
		delete(staged, path)
	}
	return nil
}

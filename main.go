package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Rookyard/docmove/internal/markdown"
	"github.com/pmezard/go-difflib/difflib"
)

var version = "dev"

const usage = `Usage:
  docmove --version
  docmove extract  [--root DIR] [--dry-run | --apply] FILE.md#heading NEW.md
  docmove refactor [--root DIR] [--dry-run | --apply] [--auto]
  docmove relocate [--root DIR] [--dry-run | --apply] FILE.md#heading DEST.md
  docmove merge    [--root DIR] [--dry-run | --apply] SOURCE.md [SOURCE.md ...] DEST.md
  docmove autolink [--root DIR] [--dry-run | --apply]

  docmove move     [--root DIR] [--dry-run | --apply] SOURCE DEST
  docmove check    [--root DIR] [--changed [--base REF]] [--summary | --format json]
  docmove refs     [--root DIR] [--routes FILE.json] FILE[#heading] | DIR/
  docmove plan     [--root DIR] [--file PLAN.json [--apply]]

Extract moves a section to a new file. Relocate appends it to an existing file.
Merge combines whole Markdown files. Refactor suggests a README cleanup.
Move updates Markdown links and MkDocs navigation. Check reports broken local links.
Refs lists incoming links. Plan prints editable JSON; --file previews enabled moves.
Nothing is written without --apply. --root defaults to the current directory.
For route maps, redirects, and other command options, run docmove <command> --help.
`

type command struct {
	verb                     string
	sources                  []string
	root, source, slug, dest string
	apply, auto              bool
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, extract))
}

type extractor func(map[string][]byte, string, string, string) (map[string][]byte, []string, error)

func run(args []string, stdout, stderr io.Writer, plan extractor) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(stdout, "docmove", version)
		return 0
	}
	if len(args) == 0 || (len(args) == 1 && helpFlag(args[0])) ||
		(len(args) == 2 && (args[0] == "extract" || args[0] == "refactor" || args[0] == "relocate" || args[0] == "merge") && helpFlag(args[1])) {
		fmt.Fprint(stdout, usage)
		return 0
	}

	switch args[0] {
	case "move":
		return runMove(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "refs":
		return runRefs(args[1:], stdout, stderr)
	case "plan":
		return runPlan(args[1:], stdout, stderr)
	case "autolink":
		return runAutolink(args[1:], stdout, stderr)
	case "refactor":
		if options, auto := takeAutoFlag(args[1:]); auto {
			return runAutoRefactor(options, stdout, stderr)
		}
	}

	cmd, err := parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n\n%s", err, usage)
		return 2
	}

	if err := cmd.run(stdout, stderr, plan); err != nil {
		fmt.Fprintf(stderr, "docmove: %v\n", err)
		return 1
	}
	return 0
}

func helpFlag(s string) bool {
	return s == "-h" || s == "--help" || s == "help"
}

func parse(args []string) (command, error) {
	cmd := command{root: "."}
	if len(args) == 0 {
		return cmd, errors.New("expected a command")
	}
	cmd.verb = args[0]
	switch cmd.verb {
	case "extract", "refactor", "relocate", "merge":
	default:
		return cmd, fmt.Errorf("unknown command %q", cmd.verb)
	}
	cmd.auto = cmd.verb == "refactor"

	var paths []string
	var dry, positional bool
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch {
		case positional:
			paths = append(paths, arg)
		case arg == "--":
			positional = true
		case arg == "--dry-run":
			dry = true
		case arg == "--apply":
			cmd.apply = true
		case arg == "--root":
			i++
			if i == len(args) {
				return cmd, errors.New("--root needs a directory")
			}
			cmd.root = args[i]
		case strings.HasPrefix(arg, "--root="):
			cmd.root = strings.TrimPrefix(arg, "--root=")
		case strings.HasPrefix(arg, "-"):
			return cmd, fmt.Errorf("unknown option %q", arg)
		default:
			paths = append(paths, arg)
		}
	}

	if cmd.apply && dry {
		return cmd, errors.New("--dry-run and --apply cannot be used together")
	}
	if cmd.root == "" {
		return cmd, errors.New("--root needs a directory")
	}
	if cmd.auto {
		if len(paths) != 0 {
			return cmd, errors.New("refactor takes no file arguments")
		}
		return cmd, nil
	}
	if cmd.verb == "merge" {
		if len(paths) < 2 {
			return cmd, errors.New("expected one or more source files followed by a Markdown destination")
		}
		cmd.sources, cmd.dest = paths[:len(paths)-1], paths[len(paths)-1]
		return cmd, distinctDocs(paths)
	}
	if len(paths) != 2 {
		if cmd.verb == "relocate" {
			return cmd, errors.New("expected a source section and an existing Markdown path")
		}
		return cmd, errors.New("expected a source section and a new Markdown path")
	}
	sep := strings.LastIndexByte(paths[0], '#')
	if sep <= 0 || sep == len(paths[0])-1 {
		return cmd, errors.New("source must be a Markdown path followed by #heading")
	}
	cmd.source, cmd.dest = paths[0][:sep], paths[1]
	var err error
	cmd.slug, err = url.PathUnescape(paths[0][sep+1:])
	if err != nil {
		return cmd, fmt.Errorf("invalid heading fragment: %w", err)
	}
	if cmd.verb == "relocate" {
		return cmd, distinctDocs([]string{cmd.source, cmd.dest})
	}
	for _, name := range []string{cmd.source, cmd.dest} {
		if !docPath(name) {
			return cmd, fmt.Errorf("expected a relative Markdown path inside the docs root, got %q", name)
		}
	}
	return cmd, nil
}

func isMarkdown(name string) bool {
	ext := filepath.Ext(name)
	return strings.EqualFold(ext, ".md") || strings.EqualFold(ext, ".markdown")
}

func skipPath(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor"
}

func docPath(name string) bool {
	return isMarkdown(name) && linkDocPath(name)
}

func linkDocPath(name string) bool {
	if name == "." || !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) ||
		(!isMarkdown(name) && !markdown.IsMDX(name)) || strings.ContainsAny(name, "\\:") || strings.ContainsFunc(name, unicode.IsControl) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if skipPath(part) {
			return false
		}
	}
	return true
}

func (cmd command) run(stdout, stderr io.Writer, plan extractor) error {
	rootPath := filepath.Clean(cmd.root)
	info, err := os.Lstat(rootPath)
	if err != nil {
		return fmt.Errorf("open docs root: %w", err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink docs root %q", cmd.root)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return fmt.Errorf("open docs root: %w", err)
	}
	defer root.Close()

	if cmd.verb == "merge" || cmd.verb == "relocate" {
		return cmd.rearrange(root, stdout, stderr)
	}
	var files, after map[string][]byte
	if cmd.auto {
		files, err = readDocs(root)
		if err != nil {
			return err
		}
		move, reason := chooseRefactor(files, func(dest string) error { return checkNew(root, dest) }, plan)
		if move == nil {
			fmt.Fprintln(stderr, "No safe refactor found:", reason)
			return nil
		}
		cmd.source, cmd.slug, cmd.dest = move.source, move.slug, move.dest
		after = move.after
		fmt.Fprintf(stderr, "Proposed: %s#%s → %s (%s)\n", cmd.source, cmd.slug, cmd.dest, move.reason)
	}

	source, err := inspect(root, cmd.source)
	if err != nil {
		return err
	}
	if source == nil || !source.Mode().IsRegular() {
		return fmt.Errorf("source %q is not a regular file", cmd.source)
	}
	if err := checkNew(root, cmd.dest); err != nil {
		return err
	}
	if !cmd.auto {
		files, err = readDocs(root)
		if err != nil {
			return err
		}
		var warnings []string
		after, warnings, err = plan(files, cmd.source, cmd.slug, cmd.dest)
		if err != nil {
			return err
		}
		for _, warning := range warnings {
			fmt.Fprintln(stderr, "warning:", warning)
		}
	}
	changed := changedFiles(files, after)
	if !cmd.apply {
		if err := previewSummary(stdout, files, after, nil); err != nil {
			return err
		}
		if err := preview(stdout, files, after, changed); err != nil {
			return err
		}
	}
	if err := reviewEdit(stdout, root, files, after, nil, cmd.apply); err != nil || !cmd.apply {
		return err
	}
	if err := apply(root, files, after, changed, cmd.dest, source.Mode().Perm()); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Updated %d file(s).\n", len(changed))
	return nil
}

// Look at each component before using it, so even a symlink inside the root
// doesn't quietly turn a move into an edit of a different document.
func inspect(root *os.Root, name string) (fs.FileInfo, error) {
	parts := strings.Split(name, "/")
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		info, err := root.Lstat(filepath.FromSlash(p))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink %q", p)
		}
		if i == len(parts)-1 {
			return info, nil
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%q is not a directory", p)
		}
	}
	return nil, nil
}

func checkNew(root *os.Root, dest string) error {
	info, err := inspect(root, dest)
	if err != nil {
		return err
	}
	if info != nil {
		return fmt.Errorf("destination %q already exists", dest)
	}
	return nil
}

func readDocs(root *os.Root) (map[string][]byte, error) {
	return readDocsMatching(root, docPath)
}

func readLinkDocs(root *os.Root) (map[string][]byte, error) {
	return readDocsMatching(root, linkDocPath)
}

func readDocsMatching(root *os.Root, match func(string) bool) (map[string][]byte, error) {
	files := make(map[string][]byte)
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if skipPath(d.Name()) && d.IsDir() {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || !match(name) {
			return nil
		}
		info, err := inspect(root, name)
		if err != nil {
			return err
		}
		if info == nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%q changed while scanning", name)
		}
		data, err := root.ReadFile(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		files[name] = data
		return nil
	})
	return files, err
}

func changedFiles(before, after map[string][]byte) []string {
	var changed []string
	for name, data := range after {
		if old, exists := before[name]; !exists || !bytes.Equal(old, data) {
			changed = append(changed, name)
		}
	}
	sort.Strings(changed)
	return changed
}

func preview(out io.Writer, before, after map[string][]byte, changed []string) error {
	buf := bufio.NewWriter(out)
	for _, name := range changed {
		old, exists := before[name]
		from := "/dev/null"
		if exists {
			from = diffPath("a/" + name)
		}
		data, remains := after[name]
		to := "/dev/null"
		if remains {
			to = diffPath("b/" + name)
		}
		if len(old) == 0 && len(data) == 0 && exists != remains {
			kind := "new"
			if exists {
				kind = "deleted"
			}
			if _, err := fmt.Fprintf(buf, "diff --git %s %s\n%s file mode 100644\n",
				diffPath("a/"+name), diffPath("b/"+name), kind); err != nil {
				return err
			}
			continue
		}
		if err := difflib.WriteUnifiedDiff(buf, difflib.UnifiedDiff{
			A: diffLines(old), B: diffLines(data), FromFile: from, ToFile: to, Context: 3,
		}); err != nil {
			return err
		}
	}
	return buf.Flush()
}

func diffPath(name string) string {
	if strings.ContainsAny(name, " \"") {
		return strconv.Quote(name)
	}
	return name
}

func diffLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	lines := strings.SplitAfter(string(data), "\n")
	end := len(lines) - 1
	if lines[end] == "" {
		return lines[:end]
	}
	lines[end] += "\n\\ No newline at end of file\n"
	return lines
}

func unchanged(root *os.Root, name string, old []byte) (fs.FileMode, error) {
	info, err := inspect(root, name)
	if err != nil {
		return 0, err
	}
	if info == nil || !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%q changed since it was read; rerun docmove", name)
	}
	data, err := root.ReadFile(filepath.FromSlash(name))
	if err != nil {
		return 0, err
	}
	if !bytes.Equal(old, data) {
		return 0, fmt.Errorf("%q changed since it was read; rerun docmove", name)
	}
	return info.Mode().Perm(), nil
}

func apply(root *os.Root, before, after map[string][]byte, changed []string, dest string, destMode fs.FileMode) error {
	if err := checkNew(root, dest); err != nil {
		return err
	}
	if _, ok := after[dest]; !ok {
		return errors.New("no destination content to write")
	}
	for _, name := range changed {
		if !docPath(name) {
			return fmt.Errorf("refusing invalid plan path %q", name)
		}
		if name != dest {
			old, ok := before[name]
			if !ok {
				return fmt.Errorf("refusing to create unplanned file %q", name)
			}
			if _, err := unchanged(root, name, old); err != nil {
				return err
			}
		}
	}

	dir := filepath.Dir(filepath.FromSlash(dest))
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	staged := make(map[string]string, len(changed))
	defer func() {
		for _, temp := range staged {
			root.Remove(temp)
		}
	}()
	for _, name := range changed {
		mode := destMode
		if name != dest {
			var err error
			mode, err = unchanged(root, name, before[name])
			if err != nil {
				return err
			}
		}
		temp, err := stage(root, filepath.Dir(filepath.FromSlash(name)), after[name], mode)
		if err != nil {
			return fmt.Errorf("prepare %q: %w", name, err)
		}
		staged[name] = temp
	}

	if err := checkNew(root, dest); err != nil {
		return err
	}
	// A hard link publishes the complete new file without replacing a path
	// another process might have created after checkNew.
	if err := root.Link(staged[dest], filepath.FromSlash(dest)); err != nil {
		return fmt.Errorf("create %q without overwriting: %w", dest, err)
	}
	for _, name := range changed {
		if name == dest {
			continue
		}
		if _, err := unchanged(root, name, before[name]); err != nil {
			return fmt.Errorf("partial move: %q was created before applying other changes: %w", dest, err)
		}
		if err := root.Rename(staged[name], filepath.FromSlash(name)); err != nil {
			return fmt.Errorf("partial move: %q was created before applying other changes: %w", dest, err)
		}
		delete(staged, name)
	}
	return nil
}

func stage(root *os.Root, dir string, data []byte, mode fs.FileMode) (string, error) {
	var nameBytes [12]byte
	if _, err := rand.Read(nameBytes[:]); err != nil {
		return "", err
	}
	temp := filepath.Join(dir, ".docmove-"+hex.EncodeToString(nameBytes[:]))
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return "", err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	if err = errors.Join(err, f.Close()); err != nil {
		root.Remove(temp)
		return "", err
	}
	return temp, nil
}

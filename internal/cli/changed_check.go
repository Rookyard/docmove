package cli

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/Rookyard/docmove/internal/workspace"
)

const defaultCheckBase = "origin/main"

type checkBaseline struct {
	commit, prefix string
	files          map[string][]byte
	modes          map[string]string
}

func readCheckBaseline(dir, base string) (checkBaseline, error) {
	var baseline checkBaseline
	worktree, err := checkGit(dir, nil, "rev-parse", "--is-inside-work-tree", "--show-prefix")
	if err != nil {
		return baseline, fmt.Errorf("--changed requires a Git worktree: %w", err)
	}
	inside, prefix, _ := strings.Cut(string(worktree), "\n")
	if strings.TrimSpace(inside) != "true" {
		return baseline, errors.New("--changed requires a Git worktree")
	}
	ref, err := checkGit(dir, nil, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return baseline, fmt.Errorf("Git base %q is unavailable; fetch it (in CI use fetch-depth: 0) or pass --base REF: %w", base, err)
	}
	commit, err := checkGit(dir, nil, "merge-base", "HEAD", strings.TrimSpace(string(ref)))
	if err != nil {
		return baseline, fmt.Errorf("cannot find a Git merge base with %q; fetch both refs and full history (in CI use fetch-depth: 0): %w", base, err)
	}
	worktreePrefix := strings.TrimSuffix(prefix, "\n")
	baseline.commit, baseline.prefix = strings.TrimSpace(string(commit)), worktreePrefix
	args := []string{"ls-tree", "--full-tree", "-r", "-t", "-z", strings.TrimSpace(string(commit))}
	if worktreePrefix != "" {
		args = append(args, "--", strings.TrimSuffix(worktreePrefix, "/"))
	}
	entries, err := checkGit(dir, nil, args...)
	if err != nil {
		return baseline, fmt.Errorf("read Git baseline tree: %w", err)
	}
	baseline.modes = map[string]string{".": "040000"}
	pages := make(map[string]string)
	wanted := make(map[string]bool)
	for entry := range bytes.SplitSeq(entries, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		meta, name, ok := strings.Cut(string(entry), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return baseline, errors.New("invalid Git baseline tree entry")
		}
		if !strings.HasPrefix(name, worktreePrefix) {
			continue
		}
		name = strings.TrimPrefix(name, worktreePrefix)
		mode, oid := fields[0], fields[2]
		baseline.modes[name] = mode
		if strings.HasPrefix(mode, "100") && workspace.LinkDocPath(name) {
			pages[name] = oid
			wanted[oid] = true
		}
	}
	blobs, err := readCheckBlobs(dir, wanted)
	if err != nil {
		return baseline, fmt.Errorf("read Markdown from Git baseline: %w", err)
	}
	baseline.files = make(map[string][]byte, len(pages))
	for name, oid := range pages {
		baseline.files[name] = blobs[oid]
	}
	return baseline, nil
}

func (b checkBaseline) siteRoutes(dir, name string) (siteRoutes, error) {
	if name == "" {
		return nil, nil
	}
	mode, exists := b.modes[name]
	if !exists {
		return nil, nil
	}
	if !strings.HasPrefix(mode, "100") {
		return nil, fmt.Errorf("baseline route map %q is not a regular file", name)
	}
	data, err := checkGit(dir, nil, "cat-file", "blob", b.commit+":"+b.prefix+name)
	if err != nil {
		return nil, fmt.Errorf("read baseline route map %q: %w", name, err)
	}
	return parseSiteRoutes(name, data)
}

func (b checkBaseline) checkPath(name string) pathCheck {
	parts := strings.Split(name, "/")
	for i := range parts {
		mode, exists := b.modes[strings.Join(parts[:i+1], "/")]
		switch {
		case !exists:
			return pathCheck{missing: true}
		case mode == "120000" || mode == "160000":
			return pathCheck{}
		case i == len(parts)-1:
			return pathCheck{file: mode != "040000"}
		case mode != "040000":
			return pathCheck{missing: true}
		}
	}
	return pathCheck{}
}

func readCheckBlobs(dir string, wanted map[string]bool) (map[string][]byte, error) {
	blobs := make(map[string][]byte, len(wanted))
	if len(wanted) == 0 {
		return blobs, nil
	}
	oids := make([]string, 0, len(wanted))
	for oid := range wanted {
		oids = append(oids, oid)
	}
	slices.Sort(oids)
	input := strings.NewReader(strings.Join(oids, "\n") + "\n")
	if err := runCheckGit(dir, input, func(out io.Reader) error {
		return readCheckBlobBatch(out, oids, blobs)
	}, "cat-file", "--batch"); err != nil {
		return nil, err
	}
	return blobs, nil
}

func readCheckBlobBatch(out io.Reader, oids []string, blobs map[string][]byte) error {
	const maxBlobBytes = 128 << 20
	reader := bufio.NewReader(out)
	for _, oid := range oids {
		header, err := reader.ReadSlice('\n')
		fields := strings.Fields(string(header))
		if err != nil || len(fields) != 3 || fields[0] != oid || fields[1] != "blob" {
			return fmt.Errorf("Git object %s unavailable; fetch the baseline blobs", oid)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 {
			return fmt.Errorf("invalid Git blob length for %s", oid)
		}
		if size > maxBlobBytes {
			return fmt.Errorf("Git baseline blob %s exceeds 128 MiB; try checking a narrower --root", oid)
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(reader, body); err != nil {
			return fmt.Errorf("read Git blob %s: %w", oid, err)
		}
		if end, err := reader.ReadByte(); err != nil || end != '\n' {
			return fmt.Errorf("missing Git blob delimiter for %s", oid)
		}
		blobs[oid] = body
	}
	if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
		if err != nil {
			return err
		}
		return errors.New("unexpected data after Git baseline blobs")
	}
	return nil
}

func checkGit(dir string, input []byte, args ...string) ([]byte, error) {
	const outputLimit = 128 << 20
	var out []byte
	err := runCheckGit(dir, bytes.NewReader(input), func(pipe io.Reader) error {
		var err error
		out, err = io.ReadAll(io.LimitReader(pipe, outputLimit+1))
		if err == nil && len(out) > outputLimit {
			return errors.New("Git baseline metadata exceeds 128 MiB; try checking a narrower --root")
		}
		return err
	}, args...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func runCheckGit(dir string, input io.Reader, read func(io.Reader) error, args ...string) error {
	gitArgs := append([]string{"--no-pager", "--no-optional-locks", "--no-replace-objects", "--literal-pathspecs", "-C", dir}, args...)
	cmd := exec.Command("git", gitArgs...)
	cmd.Stdin = input
	// An inherited Git redirect must not change which history --root reads.
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(entry), "GIT_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := read(pipe); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return errors.New(detail)
		}
		return err
	}
	return nil
}

type findingKey struct {
	source, target, fragment string
	missingPath              bool
}

func (f checkFinding) key() findingKey {
	return findingKey{f.source, f.target, f.fragment, f.missingPath}
}

func gitCheckFindings(before, after []checkFinding, oldFiles, newFiles map[string][]byte) []checkFinding {
	type digest = [sha256.Size]byte
	unmatched := func(left, right map[string][]byte) map[digest]string {
		names := make(map[digest]string)
		for name, src := range left {
			if _, exists := right[name]; exists {
				continue
			}
			sum := sha256.Sum256(src)
			if _, ambiguous := names[sum]; ambiguous {
				names[sum] = ""
			} else {
				names[sum] = name
			}
		}
		return names
	}
	added := unmatched(newFiles, oldFiles)
	renames := make(map[string]string)
	for sum, old := range unmatched(oldFiles, newFiles) {
		if next := added[sum]; old != "" && next != "" && bytes.Equal(oldFiles[old], newFiles[next]) {
			renames[old] = next
		}
	}
	if len(renames) != 0 {
		oldFiles = maps.Clone(oldFiles)
		for old, next := range renames {
			oldFiles[next] = oldFiles[old]
		}
		before = slices.Clone(before)
		for i := range before {
			if next := renames[before[i].source]; next != "" {
				// The location changed; a newly missing destination is still a new finding.
				before[i].source = next
			}
		}
	}
	return newCheckFindings(before, after, oldFiles, newFiles)
}

func newCheckFindings(before, after []checkFinding, oldFiles, newFiles map[string][]byte) []checkFinding {
	type lineKey struct {
		findingKey
		text string
	}
	lineAt := func(files map[string][]byte) func(checkFinding) string {
		cache := make(map[string][][]byte)
		return func(f checkFinding) string {
			if cache[f.source] == nil {
				cache[f.source] = bytes.Split(files[f.source], []byte("\n"))
			}
			lines := cache[f.source]
			if f.line <= 0 || f.line > len(lines) {
				return ""
			}
			return string(bytes.TrimSpace(lines[f.line-1]))
		}
	}
	oldLine, newLine := lineAt(oldFiles), lineAt(newFiles)
	counts := make(map[findingKey]int)
	exact := make(map[lineKey]int)
	for _, f := range before {
		if f.err == nil {
			counts[f.key()]++
			exact[lineKey{f.key(), oldLine(f)}]++
		}
	}

	// Match unchanged text first, so a new duplicate is reported on its own line.
	suppressed := make([]bool, len(after))
	for i, f := range after {
		if f.err == nil {
			key := lineKey{f.key(), newLine(f)}
			if exact[key] > 0 {
				exact[key]--
				counts[f.key()]--
				suppressed[i] = true
			}
		}
	}

	var findings []checkFinding
	for i, f := range after {
		if suppressed[i] {
			continue
		}
		if f.err == nil && counts[f.key()] > 0 {
			counts[f.key()]--
			continue
		}
		findings = append(findings, f)
	}
	return findings
}

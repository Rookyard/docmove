package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/Rookyard/docmove/internal/workspace"
)

type redirectChange struct {
	before, after []byte
	existing      bool
}

func (m fileMove) planRedirects(root *os.Root, entries []moveEntry) (*redirectChange, error) {
	change := &redirectChange{}
	info, err := workspace.Inspect(root, m.redirects)
	if err != nil {
		return nil, err
	}
	rules := make(map[string]string)
	if info != nil {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%q is not a regular file", m.redirects)
		}
		change.existing = true
		change.before, err = root.ReadFile(filepath.FromSlash(m.redirects))
		if err != nil {
			return nil, err
		}
		rules, err = readRedirects(change.before)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.redirects, err)
		}
	}
	original := maps.Clone(rules)
	oldEnds, err := redirectEnds(original)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", m.redirects, err)
	}

	var targets []string
	for _, entry := range entries {
		if !entry.info.Mode().IsRegular() || !workspace.IsMarkdown(entry.name) {
			continue
		}
		next := m.rebase(entry.name)
		if !utf8.ValidString(entry.name) || !utf8.ValidString(next) {
			return nil, errors.New("redirects require UTF-8 Markdown paths")
		}
		targets = append(targets, next)
		if prior, exists := rules[entry.name]; exists && prior != next {
			return nil, fmt.Errorf("%s: redirect for %q already points to %q", m.redirects, entry.name, prior)
		}
		rules[entry.name] = next
	}
	if len(targets) == 0 {
		return nil, errors.New("--redirects requires moving at least one Markdown file")
	}
	newEnds, err := redirectEnds(rules)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", m.redirects, err)
	}
	for _, target := range targets {
		if _, exists := rules[target]; exists {
			return nil, fmt.Errorf("%s: destination %q is already a redirect source", m.redirects, target)
		}
	}
	for source, end := range newEnds {
		if oldEnds[source] != end {
			rules[source] = end
		}
	}
	if maps.Equal(original, rules) {
		return nil, nil
	}
	data, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return nil, err
	}
	change.after = append(data, '\n')
	return change, nil
}

func readRedirects(data []byte) (map[string]string, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("redirect map must use UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	first, err := dec.Token()
	if err != nil || first != json.Delim('{') {
		return nil, errors.New("expected a JSON object of Markdown source and destination paths")
	}
	rules := make(map[string]string)
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		source := key.(string)
		var target string
		if err := dec.Decode(&target); err != nil {
			return nil, fmt.Errorf("invalid destination for %q: %w", source, err)
		}
		if !movePath(source) || !workspace.IsMarkdown(source) || !movePath(target) || !workspace.IsMarkdown(target) {
			return nil, fmt.Errorf("redirect %q → %q must use root-relative Markdown paths", source, target)
		}
		if _, exists := rules[source]; exists {
			return nil, fmt.Errorf("duplicate redirect for %q", source)
		}
		rules[source] = target
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected text after redirect map")
	}
	return rules, nil
}

func redirectEnds(rules map[string]string) (map[string]string, error) {
	ends := make(map[string]string, len(rules))
	for _, start := range slices.Sorted(maps.Keys(rules)) {
		if _, seen := ends[start]; seen {
			continue
		}
		seen := make(map[string]bool)
		var chain []string
		current := start
		for {
			if end, known := ends[current]; known {
				current = end
				break
			}
			next, exists := rules[current]
			if !exists {
				break
			}
			if seen[current] {
				return nil, fmt.Errorf("redirect cycle at %q", current)
			}
			seen[current] = true
			chain = append(chain, current)
			current = next
		}
		for _, source := range chain {
			ends[source] = current
		}
	}
	return ends, nil
}

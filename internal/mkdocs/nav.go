package mkdocs

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Rookyard/docmove/internal/textedit"
	"github.com/Rookyard/docmove/internal/workspace"
	"gopkg.in/yaml.v3"
)

var configs = [...]string{"mkdocs.yml", "mkdocs.yaml"}

func IsConfig(name string) bool {
	return slices.Contains(configs[:], name)
}

// PlanNav returns the original and rewritten MkDocs configs without writing them.
func PlanNav(root *os.Root, mapPath func(string) string, dirs ...string) (before, after map[string][]byte, err error) {
	before, after = make(map[string][]byte), make(map[string][]byte)
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	for _, dir := range dirs {
		for _, config := range configs {
			name := path.Join(dir, config)
			info, err := workspace.Inspect(root, name)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", name, err)
			}
			if info == nil {
				continue
			}
			if !info.Mode().IsRegular() {
				return nil, nil, fmt.Errorf("%s: not a regular file", name)
			}
			src, err := root.ReadFile(name)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", name, err)
			}
			dst, err := rewriteNav(src, dir, mapPath)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", name, err)
			}
			if !bytes.Equal(src, dst) {
				before[name], after[name] = src, dst
			}
		}
	}
	return before, after, nil
}

func rewriteNav(src []byte, configDir string, mapPath func(string) string) ([]byte, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(src))
	var doc, extra yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return src, nil
		}
		return nil, err
	}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("expected one YAML document")
	}
	top := doc.Content[0]
	if top.Kind == yaml.ScalarNode && top.Tag == "!!null" {
		return src, nil
	}
	if top.Kind != yaml.MappingNode {
		return nil, errors.New("expected a YAML mapping")
	}
	var nav, dir *yaml.Node
	for i := 0; i < len(top.Content); i += 2 {
		key, value := top.Content[i], top.Content[i+1]
		switch key.Value {
		case "<<":
			return nil, errors.New("cannot resolve top-level YAML merges while moving nav links")
		case "nav":
			if nav != nil {
				return nil, errors.New("duplicate nav key")
			}
			nav = value
		case "docs_dir":
			if dir != nil {
				return nil, errors.New("duplicate docs_dir key")
			}
			dir = value
		}
	}
	if nav == nil || nav.Tag == "!!null" {
		return src, nil
	}
	docs := "docs"
	if dir != nil {
		docs = path.Clean(dir.Value)
		if dir.Kind != yaml.ScalarNode || dir.Tag != "!!str" || dir.Value == "" ||
			docs == ".." || strings.HasPrefix(docs, "../") || strings.ContainsAny(dir.Value, "\\:\r\n") || path.IsAbs(docs) {
			return nil, errors.New("docs_dir must be a literal path within the workspace")
		}
	}
	docs = path.Join(configDir, docs)
	lines := []int{0}
	if bytes.HasPrefix(src, []byte("\ufeff")) {
		lines[0] = len("\ufeff")
	}
	for i, c := range string(src) {
		switch {
		case c == '\n' || c == '\r' && (i+1 == len(src) || src[i+1] != '\n'):
			lines = append(lines, i+1)
		case c == '\u0085' || c == '\u2028' || c == '\u2029':
			lines = append(lines, i+utf8.RuneLen(c))
		}
	}

	var edits []textedit.Edit
	err := walkMkDocsNav(nav, func(n *yaml.Node) error {
		newValue, err := moveMkDocsTarget(n.Value, docs, mapPath)
		if err != nil || newValue == n.Value {
			return err
		}
		start, end, err := navScalarSpan(src, lines, n)
		if err != nil {
			return err
		}
		edits = append(edits, textedit.Edit{Start: start, End: end, Text: formatNavTarget(newValue, n.Style)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(edits) == 0 {
		return src, nil
	}
	return textedit.Apply(src, edits), nil
}

func walkMkDocsNav(n *yaml.Node, visit func(*yaml.Node) error) error {
	switch n.Kind {
	case yaml.SequenceNode:
		for _, child := range n.Content {
			if err := walkMkDocsNav(child, visit); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Tag == "!!merge" {
				return fmt.Errorf("nav line %d: YAML merges are not supported", n.Content[i].Line)
			}
			if err := walkMkDocsNav(n.Content[i+1], visit); err != nil {
				return err
			}
		}
	case yaml.ScalarNode:
		if n.Tag != "!!str" || n.Anchor != "" {
			return fmt.Errorf("nav line %d: expected a literal string", n.Line)
		}
		return visit(n)
	default:
		return fmt.Errorf("nav line %d: aliases are not supported", n.Line)
	}
	return nil
}

func moveMkDocsTarget(value, docs string, mapPath func(string) string) (string, error) {
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || u.Path == "" || path.IsAbs(u.Path) {
		return value, nil
	}
	old := path.Join(docs, u.Path)
	moved := mapPath(old)
	if old == moved {
		return value, nil
	}
	newPath := moved
	if docs != "." {
		prefix := docs + "/"
		if !strings.HasPrefix(moved, prefix) {
			return value, fmt.Errorf("moving %q outside docs_dir %q would break a nav link", old, docs)
		}
		newPath = strings.TrimPrefix(moved, prefix)
	}
	// Keep the query and fragment verbatim. Escape path delimiters if the new filename contains them.
	oldPathEnd := len(value)
	if i := strings.IndexAny(value, "?#"); i >= 0 {
		oldPathEnd = i
	}
	if strings.Contains(value[:oldPathEnd], "%") {
		newPath = (&url.URL{Path: newPath}).EscapedPath()
	} else {
		newPath = strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(newPath)
	}
	return newPath + value[oldPathEnd:], nil
}

var plainNavTarget = regexp.MustCompile(`^[a-zA-Z0-9_./%-][a-zA-Z0-9_./%?#&=-]*$`)

func formatNavTarget(value string, style yaml.Style) string {
	switch {
	case style&yaml.SingleQuotedStyle != 0:
		return "'" + strings.ReplaceAll(value, "'", "''") + "'"
	case style&yaml.DoubleQuotedStyle != 0 || !plainNavTarget.MatchString(value):
		return strconv.Quote(value)
	default:
		return value
	}
}

func navScalarSpan(src []byte, lines []int, n *yaml.Node) (int, int, error) {
	fail := fmt.Errorf("nav line %d: cannot rewrite a multiline or explicitly tagged path", n.Line)
	if n.Line <= 0 || n.Line > len(lines) {
		return 0, 0, fail
	}
	start := lines[n.Line-1]
	for c := 1; c < n.Column && start < len(src); c++ {
		_, size := utf8.DecodeRune(src[start:])
		start += size
	}
	line := src[start:]
	if n.Line < len(lines) {
		line = src[start:lines[n.Line]]
	}
	if n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		if len(line) == 0 || (line[0] != '\'' && line[0] != '"') {
			return 0, 0, fail
		}
		quote := line[0]
		for i := 1; i < len(line); i++ {
			if quote == '"' && line[i] == '\\' {
				i++
			} else if line[i] == quote {
				if quote == '\'' && i+1 < len(line) && line[i+1] == quote {
					i++
					continue
				}
				return start, start + i + 1, nil
			}
		}
		return 0, 0, fail
	}
	if n.Style != 0 || !bytes.HasPrefix(line, []byte(n.Value)) {
		return 0, 0, fail
	}
	return start, start + len(n.Value), nil
}

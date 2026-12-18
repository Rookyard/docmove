package markdown

import (
	"bytes"
	"path"
	"regexp"
	"strings"
)

func IsMDX(name string) bool {
	return strings.EqualFold(path.Ext(name), ".mdx")
}

func LinkSpansForPath(name string, src []byte) []LinkSpan {
	links, _ := DocumentLinks(name, src)
	return links
}

// DocumentLinks only trusts ordinary Markdown before the first MDX expression
// or JSX construct. Blank metadata and imports keep byte offsets intact.
func DocumentLinks(name string, src []byte) ([]LinkSpan, bool) {
	if !IsMDX(name) {
		return LinkSpans(src), false
	}
	trusted, partial := mdxMarkdown(src)
	return LinkSpans(trusted), partial
}

var mdxImport = regexp.MustCompile(`^import[ \t]+(?:[A-Za-z_$][A-Za-z0-9_$]*[ \t]+from[ \t]+)?(?:'[^'\\]*'|"[^"\\]*");?[ \t]*$`)

func mdxMarkdown(src []byte) ([]byte, bool) {
	text := bytes.Clone(src)
	frontMatter := false
	var fence byte
	fenceSize := 0
	blank := true
	start := 0
	for line := range bytes.SplitAfterSeq(src, []byte{'\n'}) {
		lineText := strings.TrimRight(string(line), "\r\n")
		trim := strings.TrimSpace(lineText)
		end := start + len(line)
		if start == 0 && trim == "---" {
			frontMatter = true
			blankLine(text[start:end])
		} else if frontMatter {
			frontMatter = trim != "---"
			blankLine(text[start:end])
		} else if ch, n, suffix := mdxFence(lineText); fence != 0 {
			if ch == fence && n >= fenceSize && strings.TrimSpace(suffix) == "" {
				fence, fenceSize = 0, 0
				blank = true
			}
		} else if n >= 3 && (ch != '`' || !strings.ContainsRune(suffix, '`')) {
			fence, fenceSize = ch, n
		} else if blank && mdxImport.MatchString(lineText) {
			blankLine(text[start:end])
		} else {
			if hasMDXOpening(lineText) || mdxKeyword(trim, "import") || mdxKeyword(trim, "export") {
				return text[:start], true
			}
			blank = trim == ""
		}
		start = end
	}
	if frontMatter {
		return nil, true
	}
	return text, false
}

func mdxKeyword(line, word string) bool {
	tail, ok := strings.CutPrefix(line, word)
	return ok && (tail == "" || tail[0] == ' ' || tail[0] == '\t')
}

func mdxFence(line string) (byte, int, string) {
	trim := strings.TrimLeft(line, " ")
	if len(line)-len(trim) > 3 || len(trim) == 0 || trim[0] != '`' && trim[0] != '~' {
		return 0, 0, ""
	}
	for i := 1; i < len(trim); i++ {
		if trim[i] != trim[0] {
			return trim[0], i, trim[i:]
		}
	}
	return trim[0], len(trim), ""
}

func blankLine(text []byte) {
	for i := range text {
		if text[i] != '\n' && text[i] != '\r' {
			text[i] = ' '
		}
	}
}

func hasMDXOpening(line string) bool {
	for i := 0; i < len(line); {
		switch line[i] {
		case '\\':
			i++
			if i < len(line) && strings.ContainsRune("\\`<{", rune(line[i])) {
				i++
			}
		case '<', '{':
			return true
		case '`':
			end := backtickRun(line, i)
			size := end - i
			i = end
			rest := line[end:]
			for {
				tick := strings.IndexByte(rest, '`')
				if tick < 0 {
					break
				}
				closeEnd := backtickRun(rest, tick)
				if closeEnd-tick == size {
					i = len(line) - len(rest) + closeEnd
					break
				}
				rest = rest[closeEnd:]
			}
		default:
			i++
		}
	}
	return false
}

func backtickRun(line string, start int) int {
	for start < len(line) && line[start] == '`' {
		start++
	}
	return start
}

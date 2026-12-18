package markdown

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/text"
)

var htmlLinkToken = regexp.MustCompile(`(?is)<!--.*?(?:-->|$)|<!\[CDATA\[.*?(?:\]\]>|$)|<\?.*?(?:\?>|$)|<![^>]*>|<(/?)([a-z][a-z0-9:-]*)((?:[\t\n\f\r ]+[^\t\n\f\r /<>"'=]+(?:[\t\n\f\r ]*=[\t\n\f\r ]*(?:"[^"]*"|'[^']*'|[^\t\n\f\r <>"'=` + "\x60" + `]+))?)*[\t\n\f\r ]*)/?>`)
var htmlLinkAttribute = regexp.MustCompile(`(?is)[\t\n\f\r ]+([^\t\n\f\r /<>"'=]+)(?:[\t\n\f\r ]*=[\t\n\f\r ]*(?:"([^"]*)"|'([^']*)'|([^\t\n\f\r <>"'=` + "\x60" + `]+)))?`)

func htmlLinkSpans(src []byte, segments *text.Segments) []LinkSpan {
	if segments.Len() == 0 {
		return nil
	}
	first, last := segments.At(0).Start, segments.At(segments.Len()-1).Stop
	var spans []LinkSpan
	var rawElement string
	for _, token := range htmlLinkToken.FindAllSubmatchIndex(src[first:last], -1) {
		if token[4] < 0 {
			continue
		}
		tag := strings.ToLower(string(src[first+token[4] : first+token[5]]))
		closing := token[2] != token[3]
		if rawElement != "" {
			if closing && tag == rawElement && rawElement != "plaintext" {
				rawElement = ""
			}
			continue
		}
		if closing {
			continue
		}
		var attr string
		switch tag {
		case "script", "style", "textarea", "title", "xmp", "iframe", "noembed", "noframes", "plaintext":
			rawElement = tag
		case "a":
			attr = "href"
		case "img":
			attr = "src"
		}
		if attr == "" {
			continue
		}
		base := first + token[6]
		for _, m := range htmlLinkAttribute.FindAllSubmatchIndex(src[base:first+token[7]], -1) {
			if !bytes.EqualFold(src[base+m[2]:base+m[3]], []byte(attr)) {
				continue
			}
			for i, quote := range []byte{'"', '\'', 0} {
				a, b := m[4+i*2], m[5+i*2]
				if a >= 0 && a < b {
					target := string(src[base+a : base+b])
					value := strings.TrimSpace(target)
					if !strings.HasPrefix(value, "{{") || !strings.HasSuffix(value, "}}") {
						spans = append(spans, LinkSpan{Start: base + a, End: base + b, Target: target, html: true, quote: quote})
					}
					break
				}
			}
			break
		}
	}
	return spans
}

// Replacement escapes a rewritten target for the original link syntax.
func (s LinkSpan) Replacement(value string) string {
	if !s.html {
		return value
	}
	switch s.quote {
	case '"':
		return strings.ReplaceAll(value, `"`, "&quot;")
	case '\'':
		return strings.ReplaceAll(value, "'", "&#39;")
	default:
		return strings.NewReplacer(`"`, "&quot;", "'", "&#39;", "=", "&#61;", "`", "&#96;").Replace(value)
	}
}

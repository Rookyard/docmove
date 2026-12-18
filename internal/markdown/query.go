package markdown

import "strings"

var markdownQuery = strings.NewReplacer("&", "&amp;", "(", "%28", ")", "%29", " ", "%20", "<", "%3C", ">", "%3E")

// EscapeQuery keeps a URL query safe in a Markdown link destination.
func EscapeQuery(query string) string {
	return markdownQuery.Replace(query)
}

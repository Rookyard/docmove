package textedit

import "bytes"

// Edit replaces the byte range [Start, End) with Text.
type Edit struct {
	Start, End int
	Text       string
}

// Apply takes edits in ascending order without overlaps.
func Apply(src []byte, edits []Edit) []byte {
	if len(edits) == 0 {
		return src
	}
	var b bytes.Buffer
	offset := 0
	for _, e := range edits {
		b.Write(src[offset:e.Start])
		b.WriteString(e.Text)
		offset = e.End
	}
	b.Write(src[offset:])
	return b.Bytes()
}

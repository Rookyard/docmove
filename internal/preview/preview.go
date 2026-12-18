package preview

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/pmezard/go-difflib/difflib"
)

func ChangedFiles(before, after map[string][]byte) []string {
	var changed []string
	for name, data := range after {
		if old, exists := before[name]; !exists || !bytes.Equal(old, data) {
			changed = append(changed, name)
		}
	}
	sort.Strings(changed)
	return changed
}

func WriteDiff(out io.Writer, before, after map[string][]byte, changed []string) error {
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

func WriteSummary(out io.Writer, before, after map[string][]byte, deleted []string) error {
	for _, name := range ChangedFiles(before, after) {
		if _, exists := before[name]; !exists {
			if _, err := fmt.Fprintf(out, "Create %q\n", name); err != nil {
				return err
			}
		}
	}
	for _, name := range deleted {
		if _, err := fmt.Fprintf(out, "Delete %q\n", name); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(out, "Nothing written. Start from a clean Git tree or backup so you can undo an apply.")
	return err
}

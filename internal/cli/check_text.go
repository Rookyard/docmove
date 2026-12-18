package cli

import (
	"fmt"
	"io"
)

func writeCheckText(out io.Writer, checked int, base string, all, findings []checkFinding, summary bool, limit int) error {
	broken, unknown := 0, 0
	for _, finding := range findings {
		if finding.err == nil {
			broken++
		} else {
			unknown++
		}
	}
	var err error
	switch {
	case checked == 0:
		_, err = fmt.Fprintln(out, "No Markdown files checked.")
	case base == "":
		_, err = fmt.Fprintf(out, "Checked %s: %s, %s.\n",
			checkedCount(checked, "Markdown file"), checkedCount(broken, "broken local link"), checkedCount(unknown, "unverifiable link"))
	default:
		existing := 0
		for _, finding := range all {
			if finding.err == nil {
				existing++
			}
		}
		existing -= broken
		_, err = fmt.Fprintf(out, "Checked %s against the merge base with %q: %s, %s, %s.\n",
			checkedCount(checked, "Markdown file"), base, checkedCount(broken, "new broken local link"),
			checkedCount(existing, "existing broken local link"), checkedCount(unknown, "unverifiable link"))
	}
	if err != nil || summary {
		return err
	}
	if broken != 0 {
		label := "Broken local links:"
		if base != "" {
			label = "New broken local links:"
		}
		if err := writeCheckGroup(out, label, findings, false, limit); err != nil {
			return err
		}
	}
	if unknown != 0 {
		return writeCheckGroup(out, "Unverifiable links:", findings, true, limit)
	}
	return nil
}

func writeCheckGroup(out io.Writer, label string, findings []checkFinding, unknown bool, limit int) error {
	if _, err := fmt.Fprintln(out, "\n"+label); err != nil {
		return err
	}
	shown, omitted := 0, 0
	for _, finding := range findings {
		if (finding.err != nil) != unknown {
			continue
		}
		if limit > 0 && shown == limit {
			omitted++
			continue
		}
		if _, err := fmt.Fprintln(out, finding); err != nil {
			return err
		}
		shown++
	}
	if omitted != 0 {
		_, err := fmt.Fprintf(out, "  %d more not shown. Remove --limit to see all.\n", omitted)
		return err
	}
	return nil
}

func checkedCount(n int, singular string) string {
	if n != 1 {
		singular += "s"
	}
	return fmt.Sprintf("%d %s", n, singular)
}

package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const githubAnnotationLimit = 50

var githubAnnotationData = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
var githubAnnotationProperty = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")

func writeCheckGitHub(out io.Writer, dir string, checked int, base string, all, findings []checkFinding) error {
	if err := writeCheckText(githubPlainOutput{out}, checked, base, all, findings, true, 0); err != nil {
		return err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	workspace := os.Getenv("GITHUB_WORKSPACE")
	if workspace == "" {
		workspace, err = os.Getwd()
		if err != nil {
			return err
		}
	}
	for _, finding := range findings[:min(githubAnnotationLimit, len(findings))] {
		name := filepath.Join(root, filepath.FromSlash(finding.source))
		if rel, err := filepath.Rel(workspace, name); err == nil && filepath.IsLocal(rel) {
			name = rel
		}
		title := "Broken documentation link"
		if finding.err != nil {
			title = "Unverifiable documentation link"
		}
		file := githubAnnotationProperty.Replace(filepath.ToSlash(name))
		message := githubAnnotationData.Replace(finding.String())
		if _, err := fmt.Fprintf(out, "::error file=%s,line=%d,title=%s::%s\n", file, finding.line, title, message); err != nil {
			return err
		}
	}
	if len(findings) > githubAnnotationLimit {
		_, err := fmt.Fprintf(out, "Annotated %d of %d findings. Use --format text or json for the full list.\n", githubAnnotationLimit, len(findings))
		return err
	}
	return nil
}

// The runner also recognizes legacy ##[...] commands anywhere in a line.
type githubPlainOutput struct{ io.Writer }

func (out githubPlainOutput) Write(p []byte) (int, error) {
	line, newline := strings.CutSuffix(string(p), "\n")
	s := strings.NewReplacer("\r", `\r`, "\n", `\n`, "##[", `##\x5b`).Replace(line)
	if newline {
		s += "\n"
	}
	n, err := io.WriteString(out.Writer, s)
	if err != nil {
		return 0, err
	}
	if n != len(s) {
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}

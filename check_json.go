package main

import (
	"encoding/json"
	"io"
)

type checkReport struct {
	CheckedFiles int                `json:"checked_files"`
	Base         string             `json:"base,omitempty"`
	Findings     []checkReportEntry `json:"findings"`
}

type checkReportEntry struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Link     string `json:"link"`
	Target   string `json:"target"`
	Reason   string `json:"reason"`
	Fragment string `json:"fragment,omitempty"`
	Error    string `json:"error,omitempty"`
}

func writeCheckJSON(out io.Writer, checked int, base string, findings []checkFinding) error {
	report := checkReport{CheckedFiles: checked, Base: base, Findings: make([]checkReportEntry, 0, len(findings))}
	for _, finding := range findings {
		entry := checkReportEntry{
			File: finding.source, Line: finding.line, Link: finding.raw,
			Target: finding.target, Fragment: finding.fragment,
		}
		switch {
		case finding.err != nil:
			entry.Reason, entry.Error = "cannot_check", finding.err.Error()
		case finding.missingPath:
			entry.Reason = "missing_path"
		default:
			entry.Reason = "missing_heading"
		}
		report.Findings = append(report.Findings, entry)
	}
	return json.NewEncoder(out).Encode(report)
}

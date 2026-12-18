package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Rookyard/docmove/internal/workspace"
)

const (
	planVersion  = 1
	maxPlanMoves = 20
	maxPlanBytes = 1 << 20
)

type planEntry struct {
	Source      string `json:"source"`
	Heading     string `json:"heading"`
	Destination string `json:"destination"`
	Reason      string `json:"reason"`
	Enabled     bool   `json:"enabled"`
}

type refactorPlan struct {
	Version  int         `json:"version"`
	Snapshot string      `json:"snapshot"`
	Moves    []planEntry `json:"moves"`
}

func planSnapshot(files map[string][]byte) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)

	h := sha256.New()
	h.Write([]byte("docmove markdown snapshot v1\x00"))
	var length [8]byte
	for _, name := range names {
		data := files[name]
		// Lengths keep file boundaries unambiguous even when bytes contain NUL.
		binary.BigEndian.PutUint64(length[:], uint64(len(name)))
		h.Write(length[:])
		h.Write([]byte(name))
		binary.BigEndian.PutUint64(length[:], uint64(len(data)))
		h.Write(length[:])
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func readPlan(r io.Reader) (refactorPlan, error) {
	var plan refactorPlan
	raw, err := io.ReadAll(io.LimitReader(r, maxPlanBytes+1))
	if err != nil {
		return plan, fmt.Errorf("read plan: %w", err)
	}
	if len(raw) > maxPlanBytes {
		return plan, errors.New("plan is larger than 1 MiB")
	}
	if !utf8.Valid(raw) {
		return plan, errors.New("plan must be UTF-8 JSON")
	}

	var input struct {
		Version  int    `json:"version"`
		Snapshot string `json:"snapshot"`
		Moves    []struct {
			Source      string `json:"source"`
			Heading     string `json:"heading"`
			Destination string `json:"destination"`
			Reason      string `json:"reason"`
			Enabled     *bool  `json:"enabled"`
		} `json:"moves"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		return plan, fmt.Errorf("invalid plan JSON: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return plan, errors.New("plan must contain a single JSON object")
	}
	if input.Version != planVersion {
		return plan, fmt.Errorf("unsupported plan version %d (expected %d)", input.Version, planVersion)
	}
	sum, err := hex.DecodeString(input.Snapshot)
	if err != nil || len(sum) != sha256.Size || strings.ToLower(input.Snapshot) != input.Snapshot {
		return plan, errors.New("plan snapshot must be a lowercase SHA-256 digest")
	}
	if len(input.Moves) > maxPlanMoves {
		return plan, fmt.Errorf("plan exceeds the limit of %d moves", maxPlanMoves)
	}

	plan = refactorPlan{Version: input.Version, Snapshot: input.Snapshot, Moves: make([]planEntry, 0, len(input.Moves))}
	sources := make(map[[2]string]bool)
	dests := make(map[string]bool)
	for i, move := range input.Moves {
		if !workspace.DocPath(move.Source) || !workspace.DocPath(move.Destination) || strings.EqualFold(move.Source, move.Destination) {
			return refactorPlan{}, fmt.Errorf("move %d needs distinct relative Markdown paths", i+1)
		}
		if !autoSlug(move.Heading) {
			return refactorPlan{}, fmt.Errorf("move %d has an invalid heading slug %q", i+1, move.Heading)
		}
		if move.Enabled == nil {
			return refactorPlan{}, fmt.Errorf("move %d must set enabled to true or false", i+1)
		}
		key := [2]string{strings.ToLower(move.Source), move.Heading}
		dest := strings.ToLower(move.Destination)
		if sources[key] || dests[dest] {
			return refactorPlan{}, fmt.Errorf("move %d duplicates a source section or destination", i+1)
		}
		sources[key], dests[dest] = true, true
		plan.Moves = append(plan.Moves, planEntry{move.Source, move.Heading, move.Destination, move.Reason, *move.Enabled})
	}
	return plan, nil
}

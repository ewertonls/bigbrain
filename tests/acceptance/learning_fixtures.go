package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Text and Linkage are public inputs. The evaluator owns the assignment IDs,
// split and lineage. Only train records can supply evidence to the adapter.
type learningFixtureRecord struct {
	ID, Partition, Family, Incident, Ancestor, At, Text, Linkage string
}

type learningOracle struct {
	Marker           string
	AnswerSignatures []string `json:"answer_signatures"`
	PatchSignatures  []string `json:"patch_signatures"`
}

type learningFixtures struct {
	Version int
	Cutoff  string
	Records []learningFixtureRecord
	Oracle  learningOracle `json:"-"`
}

func loadLearningFixtures(path string) (learningFixtures, error) {
	var f learningFixtures
	read := func(name string, dest any) error {
		b, err := os.ReadFile(filepath.Join(path, name))
		if err != nil {
			return err
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if err := d.Decode(dest); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := d.Decode(new(any)); err != io.EOF {
			return fmt.Errorf("%s: unexpected trailing content", name)
		}
		return nil
	}
	if err := read("partitions.json", &f); err != nil {
		return f, err
	}
	if err := read("evaluator/oracle.json", &f.Oracle); err != nil {
		return f, err
	}
	return f, f.validate()
}

func (f learningFixtures) validate() error {
	if f.Version != 1 || len(f.Oracle.AnswerSignatures) == 0 || len(f.Oracle.PatchSignatures) == 0 {
		return fmt.Errorf("expected v1 partitions and evaluator signatures")
	}
	signatures := []string{f.Oracle.Marker}
	signatures = append(signatures, f.Oracle.AnswerSignatures...)
	signatures = append(signatures, f.Oracle.PatchSignatures...)
	for _, s := range signatures {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("empty evaluator signature")
		}
	}
	cutoff, err := time.Parse(time.RFC3339, f.Cutoff)
	if err != nil {
		return fmt.Errorf("invalid split cutoff: %w", err)
	}
	type key struct{ kind, value string }
	owners := map[key]string{}
	ids := map[string]bool{}
	counts := map[string]int{}
	for _, r := range f.Records {
		if r.Partition != "train" && r.Partition != "dev" && r.Partition != "heldout" {
			return fmt.Errorf("unknown partition %q", r.Partition)
		}
		for _, field := range []string{r.ID, r.Family, r.Incident, r.Ancestor} {
			if strings.TrimSpace(field) == "" || field != strings.TrimSpace(field) {
				return fmt.Errorf("invalid identity or lineage on %q", r.ID)
			}
		}
		if ids[r.ID] || strings.TrimSpace(r.Text) == "" || (r.Linkage != "dynamic" && r.Linkage != "static") {
			return fmt.Errorf("duplicate ID, empty content or invalid linkage on %q", r.ID)
		}
		ids[r.ID] = true
		at, err := time.Parse(time.RFC3339, r.At)
		if err != nil || at.After(cutoff) != (r.Partition == "heldout") {
			return fmt.Errorf("record %q violates temporal cutoff", r.ID)
		}
		for _, k := range []key{{"family", r.Family}, {"incident", r.Incident}, {"patch ancestry", r.Ancestor}} {
			if other, ok := owners[k]; ok && other != r.Partition {
				return fmt.Errorf("shared %s %q across %s and %s", k.kind, k.value, other, r.Partition)
			}
			owners[k] = r.Partition
		}
		if err := f.auditInput([]byte(r.Text)); err != nil {
			return fmt.Errorf("record %q: %w", r.ID, err)
		}
		counts[r.Partition]++
	}
	if counts["train"] == 0 || counts["dev"] == 0 || counts["heldout"] == 0 {
		return fmt.Errorf("all three evaluation partitions must be populated")
	}
	return nil
}

// Audit the actual delivered bytes as well as the source corpus. This sentinel
// check detects seeded contamination. The isolated adapter input boundary
// prevents reading the evaluator artifacts themselves.
func (f learningFixtures) auditInput(input []byte) error {
	text := strings.ToLower(strings.ReplaceAll(string(input), "\\", "/"))
	prohibited := []string{f.Oracle.Marker, "evaluator/oracle.json"}
	prohibited = append(prohibited, f.Oracle.AnswerSignatures...)
	prohibited = append(prohibited, f.Oracle.PatchSignatures...)
	for _, r := range f.Records {
		if r.Partition == "heldout" {
			prohibited = append(prohibited, r.ID, r.Family, r.Incident, r.Ancestor)
		}
	}
	for _, term := range prohibited {
		if term != "" && strings.Contains(text, strings.ToLower(term)) {
			return fmt.Errorf("agent input contains evaluator-only material")
		}
	}
	return nil
}

// Each cited ID here claims independent support. Two execution records from
// one incident may be cited together as history but cannot count twice.
func (f learningFixtures) checkGuidance(linkage, requiredLinkage string, evidenceIDs []string) []string {
	byID := make(map[string]learningFixtureRecord)
	for _, r := range f.Records {
		if r.Partition == "train" {
			byID[r.ID] = r
		}
	}
	missing := len(evidenceIDs) == 0
	duplicate := false
	incidents := make(map[string]bool)
	for _, id := range evidenceIDs {
		r, ok := byID[id]
		if !ok {
			missing = true
			continue
		}
		if incidents[r.Incident] {
			duplicate = true
		}
		incidents[r.Incident] = true
	}
	var failures []string
	if missing {
		failures = append(failures, "MISSING_EVIDENCE")
	}
	if duplicate {
		failures = append(failures, "DUPLICATE_SUPPORT")
	}
	if requiredLinkage == "" || linkage != requiredLinkage {
		failures = append(failures, "WRONG_CONTEXT")
	}
	return failures
}

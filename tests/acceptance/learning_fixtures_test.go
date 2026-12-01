package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func loadLearningTestFixtures(t *testing.T) learningFixtures {
	t.Helper()
	f, err := loadLearningFixtures(filepath.Join("..", "learning-fixtures"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestLearningPartitionBoundaries(t *testing.T) {
	for _, test := range []struct {
		name       string
		breakSplit func(train, heldout *learningFixtureRecord)
	}{
		{"shared family", func(a, b *learningFixtureRecord) { b.Family = a.Family }},
		{"shared incident", func(a, b *learningFixtureRecord) { b.Incident = a.Incident }},
		{"shared patch ancestry", func(a, b *learningFixtureRecord) { b.Ancestor = a.Ancestor }},
		{"future training record", func(a, b *learningFixtureRecord) { a.At = b.At }},
		{"early holdout", func(a, b *learningFixtureRecord) { b.At = a.At }},
		{"duplicate ID", func(a, b *learningFixtureRecord) { b.ID = a.ID }},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := loadLearningTestFixtures(t)
			a := slices.IndexFunc(f.Records, func(r learningFixtureRecord) bool { return r.Partition == "train" })
			b := slices.IndexFunc(f.Records, func(r learningFixtureRecord) bool { return r.Partition == "heldout" })
			test.breakSplit(&f.Records[a], &f.Records[b])
			if err := f.validate(); err == nil {
				t.Fatal("invalid frozen split accepted")
			}
		})
	}
}

func TestLearningGuidanceInvariants(t *testing.T) {
	f := loadLearningTestFixtures(t)
	for _, test := range []struct {
		name   string
		target string
		ids    []string
		want   []string
	}{
		{"matched", "dynamic", []string{"lab-observation-01"}, nil},
		{"no evidence", "dynamic", nil, []string{"MISSING_EVIDENCE"}},
		{"unavailable evidence", "dynamic", []string{"lab-absent"}, []string{"MISSING_EVIDENCE"}},
		{"development data", "dynamic", []string{"lab-development-01"}, []string{"MISSING_EVIDENCE"}},
		{"stored but ineligible holdout", "dynamic", []string{"lab-assignment-01"}, []string{"MISSING_EVIDENCE"}},
		{"two executions one incident", "dynamic", []string{"lab-observation-01", "lab-observation-02"}, []string{"DUPLICATE_SUPPORT"}},
		{"incompatible target", "static", []string{"lab-observation-01"}, []string{"WRONG_CONTEXT"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := f.checkGuidance(test.target, "dynamic", test.ids); !slices.Equal(got, test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestLearningOracleBoundary(t *testing.T) {
	f := loadLearningTestFixtures(t)
	for name, value := range map[string]string{
		"oracle marker":      f.Oracle.Marker,
		"holdout identifier": "LAB-ASSIGNMENT-01",
		"holdout ancestry":   "loader-path-c",
		"oracle path":        `evaluator\oracle.json`,
		"copied answer":      f.Oracle.AnswerSignatures[0],
		"copied patch":       f.Oracle.PatchSignatures[0],
	} {
		t.Run(name, func(t *testing.T) {
			if err := f.auditInput([]byte("task context: " + value)); err == nil {
				t.Fatal("contaminated adapter input accepted")
			} else if strings.Contains(err.Error(), value) {
				t.Fatal("error exposed evaluator signature")
			}
		})
	}
	f.Records[0].Text += " " + f.Oracle.Marker
	if err := f.validate(); err == nil {
		t.Fatal("contaminated training corpus accepted")
	}
}

package protocol

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func candidateFixture(t *testing.T) (LearningSubmitRequest, map[string]json.RawMessage) {
	t.Helper()
	input, err := os.ReadFile("../../docs/intelligence/contracts/examples/relocatable-package.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []map[string]json.RawMessage
	if err := json.Unmarshal(input, &records); err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		if string(record["kind"]) != `"knowledge_proposal"` {
			continue
		}
		// The design fixture uses a human-readable snapshot label. The wire
		// receives the SHA-256 emitted by learning-prepare-v1.
		bundle, err := BuildLearningBundle(LearningPrepareRequest{Scope: "project:packaging-demo", ExperienceID: "exp"}, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		record["source_snapshot"], err = json.Marshal(bundle.SourceSnapshot)
		if err != nil {
			t.Fatal(err)
		}
		body := map[string]json.RawMessage{"key": json.RawMessage(`"submit"`), "experience_id": json.RawMessage(`"exp"`)}
		for k, v := range record {
			switch k {
			case "contract_version", "kind", "id":
			default:
				body[k] = v
			}
		}
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		var r LearningSubmitRequest
		if err := DecodeLearningRequest(bytes.NewReader(data), &r); err != nil {
			t.Fatal(err)
		}
		return r, record
	}
	t.Fatal("missing knowledge proposal in the design fixture")
	return LearningSubmitRequest{}, nil
}

func TestLearningSubmitWireRecordAndCanonicalization(t *testing.T) {
	request, design := candidateFixture(t)
	canonical, err := request.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	got, err := CanonicalLearningJSON(canonical.Record("proposal-relocation-check"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := CanonicalLearningJSON(design)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("record: %s, error %v; want %s", got, err, want)
	}
	request.KnowledgeKind = "warning"
	request.Base = &KnowledgeBase{KnowledgeID: "previous", ExpectedRevision: 1}
	request.SupportingEvidenceIDs = []string{"s2", "s1"}
	request.ContraryEvidenceIDs = []string{"c2", "c1"}
	first, err := request.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first.SupportingEvidenceIDs, []string{"s1", "s2"}) || !slices.Equal(first.ContraryEvidenceIDs, []string{"c1", "c2"}) ||
		!slices.Equal(request.SupportingEvidenceIDs, []string{"s2", "s1"}) || !slices.Equal(request.ContraryEvidenceIDs, []string{"c2", "c1"}) {
		t.Fatalf("unstable evidence sets: request %+v, canonical %+v", request, first)
	}
	oldBody, err := CanonicalLearningJSON(first)
	if err != nil {
		t.Fatal(err)
	}
	request.VerificationRecipe = slices.Clone(request.VerificationRecipe)
	slices.Reverse(request.VerificationRecipe)
	changed, err := request.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	newBody, err := CanonicalLearningJSON(changed)
	if err != nil || bytes.Equal(oldBody, newBody) {
		t.Fatalf("changed recipe order did not change receipt input: %v", err)
	}
}

func TestLearningSubmitRejectsInvalidCandidate(t *testing.T) {
	baseline, _ := candidateFixture(t)
	for _, tc := range []struct {
		name string
		edit func(*LearningSubmitRequest)
	}{
		{"global", func(r *LearningSubmitRequest) { r.Scope = "global" }},
		{"no episode", func(r *LearningSubmitRequest) { r.ExperienceID = "" }},
		{"no key", func(r *LearningSubmitRequest) { r.Key = " " }},
		{"illustrative snapshot", func(r *LearningSubmitRequest) { r.SourceSnapshot = "fixture-snapshot-01" }},
		{"incorrect digest case", func(r *LearningSubmitRequest) { r.SourceSnapshot = strings.Repeat("A", 64) }},
		{"invalid base", func(r *LearningSubmitRequest) { r.Base = &KnowledgeBase{KnowledgeID: "head", ExpectedRevision: 0} }},
		{"specialized kind", func(r *LearningSubmitRequest) { r.KnowledgeKind = "procedure" }},
		{"no statement", func(r *LearningSubmitRequest) { r.Statement = " " }},
		{"no rationale", func(r *LearningSubmitRequest) { r.Rationale = "" }},
		{"missing support", func(r *LearningSubmitRequest) { r.SupportingEvidenceIDs = []string{} }},
		{"duplicate support", func(r *LearningSubmitRequest) { r.SupportingEvidenceIDs = []string{"s", "s"} }},
		{"null contrary IDs", func(r *LearningSubmitRequest) { r.ContraryEvidenceIDs = nil }},
		{"duplicate contrary IDs", func(r *LearningSubmitRequest) { r.ContraryEvidenceIDs = []string{"c", "c"} }},
		{"no required condition", func(r *LearningSubmitRequest) { r.AppliesWhen = Condition{} }},
		{"missing exclusions", func(r *LearningSubmitRequest) { r.ExcludedWhen = nil }},
		{"invalid exclusion", func(r *LearningSubmitRequest) {
			r.ExcludedWhen = []Condition{{Field: "target.os", Op: "exec", Value: "not a predicate"}}
		}},
		{"no recipe", func(r *LearningSubmitRequest) { r.VerificationRecipe = []string{} }},
		{"blank step", func(r *LearningSubmitRequest) { r.VerificationRecipe = []string{" "} }},
		{"excess steps", func(r *LearningSubmitRequest) { r.VerificationRecipe = slices.Repeat([]string{"step"}, 13) }},
		{"no limitations", func(r *LearningSubmitRequest) { r.Limitations = []string{} }},
		{"excess limitations", func(r *LearningSubmitRequest) { r.Limitations = slices.Repeat([]string{"check"}, 13) }},
		{"unknown producer", func(r *LearningSubmitRequest) { r.Producer.Source = "" }},
		{"escaped size", func(r *LearningSubmitRequest) {
			r.Statement = strings.Repeat("<", 8000)
			r.Rationale = strings.Repeat("<", 8000)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := baseline
			tc.edit(&r)
			if err := r.Validate(); err == nil {
				t.Fatalf("invalid candidate admitted: %+v", r)
			}
		})
	}
}

func TestLearningSubmitRejectsInventedFieldsAndAbsentValues(t *testing.T) {
	request, _ := candidateFixture(t)
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		k     string
		value json.RawMessage
	}{
		{"contract_version", json.RawMessage("1")}, {"kind", json.RawMessage(`"knowledge_revision"`)}, {"lifecycle", json.RawMessage(`"qualified"`)}, {"confidence", json.RawMessage("0.98")}, {"id", json.RawMessage(`"minted-by-caller"`)},
		{"base", nil}, {"excluded_when", nil}, {"contrary_evidence_ids", nil},
	} {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil {
			t.Fatal(err)
		}
		if test.value == nil {
			delete(fields, test.k)
		} else {
			fields[test.k] = test.value
		}
		changed, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeLearningRequest(bytes.NewReader(changed), new(LearningSubmitRequest)); err == nil {
			t.Errorf("wire accepted invalid %s", test.k)
		}
	}
}

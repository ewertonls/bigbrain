package protocol

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func qualificationFixture() KnowledgeQualifyRequest {
	return KnowledgeQualifyRequest{Scope: "project:demo", Key: "decision", ProposalID: "proposal", SourceSnapshot: strings.Repeat("d", 64),
		Decision: "accept", Rationale: "The recorded startup test covers this condition.",
		ReviewAttribution: ReviewAttribution{Reviewer: "Reviewer A", PolicyVersion: "assisted-v1", ReviewedAt: "2026-11-01T07:00:00.100-03:00"}}
}

func TestQualificationRequestsCanonicalizeAttribution(t *testing.T) {
	first := qualificationFixture()
	for _, decision := range []string{"accept", "reject", "narrow", "dispute"} {
		request := first
		request.Decision = decision
		request.ExpectedReviewID = new("previous")
		got, err := request.Canonical()
		if err != nil || got.ReviewedAt != "2026-11-01T10:00:00.1Z" || got.Decision != decision || got.ExpectedReviewID == nil || *got.ExpectedReviewID != "previous" {
			t.Fatalf("%s: %+v, %v", decision, got, err)
		}
		same := request
		same.ReviewedAt = "2026-11-01t10:00:00.100000000z"
		equivalent, err := same.Canonical()
		if err != nil || equivalent != got {
			t.Fatalf("equivalent review time: %+v, %v", equivalent, err)
		}
	}
	if err := first.Validate(); err != nil || first.ExpectedReviewID != nil {
		t.Fatalf("first decision: %+v, %v", first, err)
	}
	for _, edit := range []func(*KnowledgeQualifyRequest){
		func(r *KnowledgeQualifyRequest) { r.Scope = "global" },
		func(r *KnowledgeQualifyRequest) { r.Key = " " },
		func(r *KnowledgeQualifyRequest) { r.ProposalID = "" },
		func(r *KnowledgeQualifyRequest) { r.SourceSnapshot = "fixture" },
		func(r *KnowledgeQualifyRequest) { r.ExpectedReviewID = new(" ") },
		func(r *KnowledgeQualifyRequest) { r.Decision = "publish" },
		func(r *KnowledgeQualifyRequest) { r.Rationale = "" },
		func(r *KnowledgeQualifyRequest) { r.Reviewer = strings.Repeat("á", 129) },
		func(r *KnowledgeQualifyRequest) { r.PolicyVersion = " " },
		func(r *KnowledgeQualifyRequest) { r.ReviewedAt = "tomorrow" },
	} {
		request := first
		edit(&request)
		if err := request.Validate(); err == nil {
			t.Errorf("accepted malformed decision: %+v", request)
		}
	}
}

func TestQualificationWireRejectsServerFieldsAndRequiresNullablePredecessor(t *testing.T) {
	body, err := json.Marshal(qualificationFixture())
	if err != nil {
		t.Fatal(err)
	}
	var parsed KnowledgeQualifyRequest
	if err := DecodeLearningRequest(bytes.NewReader(body), &parsed); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"expected_review_id", "reviewer_origin", "allowed_scope", "allowed_kinds", "lifecycle", "revision", "confidence", "approved"} {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil {
			t.Fatal(err)
		}
		if key == "expected_review_id" {
			delete(fields, key)
		} else {
			fields[key] = json.RawMessage(`"forged"`)
		}
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeLearningRequest(bytes.NewReader(data), new(KnowledgeQualifyRequest)); err == nil {
			t.Errorf("accepted invalid review field %q", key)
		}
	}
}

func TestKnowledgeReadScopeAndRevision(t *testing.T) {
	for _, test := range []struct {
		scope   string
		include bool
		rev     *int64
		valid   bool
	}{
		{"project:demo", false, nil, true}, {"project:demo", true, new(int64(2)), true},
		{"global", false, nil, true}, {"global", true, nil, false}, {"project:", false, nil, false},
		{"project:demo", false, new(int64(0)), false},
	} {
		r := KnowledgeReadRequest{Scope: test.scope, KnowledgeID: "family", Revision: test.rev, IncludeGlobal: test.include}
		if err := r.Validate(); (err == nil) != test.valid {
			t.Fatalf("read %+v: %v", r, err)
		}
	}
	for _, body := range []string{
		`{"scope":"project:X","knowledge_id":"x","revision":null}`,
		`{"scope":"project:X","knowledge_id":"x","include_global":false}`,
		`{"scope":"project:X","knowledge_id":"x","include_global":0,"revision":null}`,
	} {
		if err := DecodeLearningRequest(strings.NewReader(body), new(KnowledgeReadRequest)); err == nil {
			t.Errorf("accepted incomplete read %s", body)
		}
	}
}

func TestKnowledgeRevisionMatchesReviewedPublicFixture(t *testing.T) {
	data, err := os.ReadFile("../../docs/intelligence/contracts/examples/application-result.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []json.RawMessage
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	for _, raw := range records {
		var tag struct {
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(raw, &tag); err != nil {
			t.Fatal(err)
		}
		if tag.Kind != "knowledge_revision" {
			continue
		}
		var revision KnowledgeRevision
		if err := DecodeLearningRequest(bytes.NewReader(raw), &revision); err != nil {
			t.Fatal(err)
		}
		if revision.Revision != 1 || revision.Scope != "global" || revision.Lifecycle != "qualified" || revision.Review.Reviewer == "" {
			t.Fatalf("lost public revision or attribution: %+v", revision)
		}
		got, err := CanonicalLearningJSON(revision)
		if err != nil {
			t.Fatal(err)
		}
		want, err := CanonicalLearningJSON(raw)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("revision changed: %s vs %s, %v", got, want, err)
		}
		return
	}
	t.Fatal("fixture lacks a public revision")
}

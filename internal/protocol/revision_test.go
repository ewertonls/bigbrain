package protocol

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestKnowledgeRestorePrepareRequest(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"scope":"project:A","knowledge_id":"family","expected_revision":2,"revert_revision":1}`, true},
		{`{"scope":"global","knowledge_id":"family","expected_revision":2,"revert_revision":1}`, false},
		{`{"scope":"project:A","knowledge_id":"","expected_revision":2,"revert_revision":1}`, false},
		{`{"scope":"project:A","knowledge_id":"family","expected_revision":2,"revert_revision":2}`, false},
		{`{"scope":"project:A","knowledge_id":"family","expected_revision":2,"revert_revision":0}`, false},
		{`{"scope":"project:A","knowledge_id":"family","expected_revision":2}`, false},
		{`{"scope":"project:A","knowledge_id":"family","revert_revision":1}`, false},
	} {
		var req KnowledgeRestorePrepareRequest
		err := DecodeLearningRequest(strings.NewReader(tc.body), &req)
		if err == nil {
			err = req.Validate()
		}
		if (err == nil) != tc.valid {
			t.Errorf("prepare restore %s: %v", tc.body, err)
		}
	}
}

func TestKnowledgeReviseRequest(t *testing.T) {
	replace := KnowledgeReviseRequest{Scope: "project:demo", Key: "revision", KnowledgeID: "family", ExpectedRevision: 2,
		ProposalID: new("proposal"), SourceSnapshot: strings.Repeat("a", 64), Review: qualificationFixture().ReviewAttribution}
	restore := replace
	restore.ProposalID, restore.RevertRevision = nil, new(int64(1))
	for _, req := range []KnowledgeReviseRequest{replace, restore} {
		body, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var parsed KnowledgeReviseRequest
		if err := DecodeLearningRequest(bytes.NewReader(body), &parsed); err != nil {
			t.Fatal(err)
		}
		canonical, err := parsed.Canonical()
		if err != nil || canonical.Review.ReviewedAt != "2026-11-01T10:00:00.1Z" {
			t.Fatalf("canonical request: %+v, %v", canonical, err)
		}
		for _, field := range []string{"proposal_id", "revert_revision", "expected_revision", "source_snapshot", "review"} {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Fatal(err)
			}
			delete(fields, field)
			incomplete, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			if DecodeLearningRequest(bytes.NewReader(incomplete), new(KnowledgeReviseRequest)) == nil {
				t.Errorf("accepted missing %s in %s", field, incomplete)
			}
		}
	}
	for _, edit := range []func(*KnowledgeReviseRequest){
		func(r *KnowledgeReviseRequest) { r.Scope = "global" },
		func(r *KnowledgeReviseRequest) { r.Key = " " },
		func(r *KnowledgeReviseRequest) { r.KnowledgeID = "" },
		func(r *KnowledgeReviseRequest) { r.ExpectedRevision = 0 },
		func(r *KnowledgeReviseRequest) { r.SourceSnapshot = "old" },
		func(r *KnowledgeReviseRequest) { r.Review.ReviewedAt = "tomorrow" },
		func(r *KnowledgeReviseRequest) { r.ProposalID = new("proposal") },
		func(r *KnowledgeReviseRequest) { r.RevertRevision = nil },
		func(r *KnowledgeReviseRequest) { r.RevertRevision = new(int64(0)) },
		func(r *KnowledgeReviseRequest) { r.RevertRevision = new(r.ExpectedRevision) },
		func(r *KnowledgeReviseRequest) { r.ProposalID, r.RevertRevision = new(" "), nil },
	} {
		req := restore
		edit(&req)
		if req.Validate() == nil {
			t.Errorf("accepted invalid revision: %+v", req)
		}
	}
}

func TestAdviceRejectsUnusableRestoreLineage(t *testing.T) {
	v := KnowledgeRevision{Scope: "project:demo", Revision: 3, RevertRevision: new(int64(1)), KnowledgeKind: "warning",
		Statement: "Check the installed library.", ApprovedSource: "Install receipt", VerificationRecipe: []string{"Run the package."},
		AppliesWhen: Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []Condition{}}
	if err := v.ValidateAdviceContent(); err != nil {
		t.Fatal(err)
	}
	for _, ordinal := range []int64{0, 2, 3, 4} {
		v.RevertRevision = &ordinal
		if err := v.ValidateAdviceContent(); err == nil {
			t.Errorf("accepted revert_revision %d on revision 3", ordinal)
		}
	}
	v.Scope, v.RevertRevision = "global", new(int64(1))
	if err := v.ValidateAdviceContent(); err == nil {
		t.Fatal("accepted private restore provenance on a publication")
	}
}

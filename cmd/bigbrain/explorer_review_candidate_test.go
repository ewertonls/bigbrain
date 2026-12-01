package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func reviewHistoryFixture(id string) protocol.HistoryResult {
	const scope = "project:A"
	return protocol.HistoryResult{
		Memory: protocol.Memory{ID: id, Scope: scope, Type: "lesson_proposal"},
		Candidate: &protocol.CandidateHistory{KnowledgeProposalRecord: protocol.KnowledgeProposalRecord{
			ContractVersion: 1, Kind: "knowledge_proposal", ID: id,
			KnowledgeProposal: protocol.KnowledgeProposal{
				Scope: scope, KnowledgeKind: "warning", Statement: id,
				AppliesWhen:    protocol.Condition{Field: "native_library.available", Op: "eq", Value: false},
				SourceSnapshot: strings.Repeat("a", 64), SupportingEvidenceIDs: []string{"original"},
				ContraryEvidenceIDs: []string{},
			},
		}, RequiredSupportCount: 1, Status: "active", Lifecycle: "candidate"},
		Related: []protocol.RelatedMemory{{ID: "original", Scope: scope, Status: "active", Path: protocol.Path{
			Scope: scope, FromID: id, ToID: "original", Kind: "derived_from", Direction: "forward",
		}}},
	}
}

func TestExplorerReviewCandidateRetainsExactStaleSelection(t *testing.T) {
	const scope = "project:A"
	const expected int64 = math.MaxInt64 - 1
	q := reviewCandidateInput{Scope: scope, ProposalID: "pending"}
	proposal := reviewHistoryFixture(q.ProposalID)
	proposal.Candidate.Base = &protocol.KnowledgeBase{KnowledgeID: "family", ExpectedRevision: expected}
	proposal.Candidate.RequiredContraryCount = 2
	proposal.Candidate.ContraryEvidenceIDs = []string{"beyond-related-page"}
	proposal.Candidate.ReviewsTruncated = true
	proposal.Candidate.Reviews = []protocol.QualificationReview{
		{ID: "previous", Scope: scope, ProposalID: q.ProposalID, Decision: "dispute"},
		{ID: "latest", Scope: scope, ProposalID: q.ProposalID, Decision: "narrow"},
	}
	proposal.Candidate.Lifecycle = "needs_revision"
	// A malformed related row cannot supply another project's status or text.
	proposal.Related = append(proposal.Related, protocol.RelatedMemory{ID: "beyond-related-page", Scope: "project:B",
		Status: "invalidated", Source: "B-secret", Path: protocol.Path{Kind: "contrary_evidence", Direction: "forward", Scope: scope}})
	baseProposal := reviewHistoryFixture("base-proposal")
	baseProposal.Candidate.SupportingEvidenceIDs = []string{"base-proof"}
	baseProposal.Related[0].ID = "base-proof"
	baseProposal.Related[0].Path.ToID = "base-proof"
	baseProposal.Related[0].Status = "invalidated"
	grant, err := json.Marshal(protocol.QualificationReview{ID: "grant", Scope: scope, ProposalID: "base-proposal", Decision: "accept"})
	if err != nil {
		t.Fatal(err)
	}
	base := protocol.KnowledgeReadResult{Revision: protocol.KnowledgeRevision{
		KnowledgeID: "family", Scope: scope, Revision: expected, Lifecycle: "superseded", Statement: "old statement",
	}, Review: grant, SupportStatus: "stale"}
	head := base
	head.Revision.Revision, head.Revision.Statement, head.Revision.Lifecycle = math.MaxInt64, "new statement", "qualified"
	var calls []string
	result, err := inspectReviewCandidate(q, func(op string, req interface{ Validate() error }) (json.RawMessage, error) {
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
		switch r := req.(type) {
		case protocol.HistoryRequest:
			if op != "history" || r.Scope != scope || r.IncludeGlobal {
				t.Fatalf("history escaped project: %s %+v", op, r)
			}
			calls = append(calls, r.ID)
			switch r.ID {
			case q.ProposalID:
				return json.Marshal(proposal)
			case "base-proposal":
				return json.Marshal(baseProposal)
			}
		case protocol.KnowledgeReadRequest:
			if op != "knowledge-read-v1" || r.Scope != scope || r.IncludeGlobal || r.KnowledgeID != "family" {
				t.Fatalf("knowledge escaped project or family: %s %+v", op, r)
			}
			if r.Revision == nil {
				calls = append(calls, "current")
				return json.Marshal(head)
			}
			if *r.Revision == expected {
				calls = append(calls, "exact-base")
				return json.Marshal(base)
			}
		}
		t.Fatalf("unexpected read: %s %+v", op, req)
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"pending", "exact-base", "base-proposal", "current"}) ||
		result.BaseStatus != "available" || result.ExpectedReviewID == nil || *result.ExpectedReviewID != "latest" ||
		result.ExpectedRevisionText != "9223372036854775806" || result.CurrentRevisionText != "9223372036854775807" ||
		result.Candidate.SourceSnapshot != proposal.Candidate.SourceSnapshot || result.Base.Revision.Statement != "old statement" ||
		result.Current.Revision.Statement != "new statement" {
		t.Fatalf("selection or identity changed: calls=%v result=%+v", calls, result)
	}
	for _, pair := range []struct{ text, value string }{
		{result.CandidateJSON, `"expected_revision":9223372036854775806`},
		{result.CandidateJSON, `"value":false`}, {result.BaseJSON, `"revision":9223372036854775806`},
		{result.CurrentJSON, `"revision":9223372036854775807`},
	} {
		if !strings.Contains(pair.text, pair.value) {
			t.Fatalf("lost exact JSON %s: %s", pair.value, pair.text)
		}
	}
	wantStatus := map[string]string{"beyond-related-page": "uninspected", "original": "active", "base-proof": "invalidated"}
	if result.BaseEvidence == nil || !reflect.DeepEqual(result.BaseEvidence.SupportingEvidenceIDs, []string{"base-proof"}) ||
		result.BaseEvidence.RequiredSupportCount != 1 || !reflect.DeepEqual(result.EvidenceStatus, wantStatus) {
		t.Fatalf("evidence: %+v, %+v", result.BaseEvidence, result.EvidenceStatus)
	}
	raw, err := json.Marshal(result)
	if err != nil || bytes.Contains(raw, []byte("B-secret")) || bytes.Contains(raw, []byte("project:B")) {
		t.Fatalf("unexpected foreign data on wire: %s (%v)", raw, err)
	}
}

func TestExplorerReviewCandidateMissingBaseAndSources(t *testing.T) {
	q := reviewCandidateInput{Scope: "project:A", ProposalID: "pending"}
	for _, mode := range []string{"new proposal", "deleted base", "deleted base proposal", "read failed"} {
		t.Run(mode, func(t *testing.T) {
			proposal := reviewHistoryFixture(q.ProposalID)
			if mode != "new proposal" {
				proposal.Candidate.Base = &protocol.KnowledgeBase{KnowledgeID: "family", ExpectedRevision: 1}
			}
			wantErr := protocol.NewError("DAEMON_UNAVAILABLE", "The daemon stopped.")
			result, err := inspectReviewCandidate(q, func(op string, req interface{ Validate() error }) (json.RawMessage, error) {
				switch r := req.(type) {
				case protocol.HistoryRequest:
					if r.ID == q.ProposalID {
						return json.Marshal(proposal)
					}
				case protocol.KnowledgeReadRequest:
					if mode == "read failed" {
						return nil, wantErr
					}
					if mode == "deleted base proposal" {
						return json.Marshal(protocol.KnowledgeReadResult{
							Revision: protocol.KnowledgeRevision{KnowledgeID: "family", Scope: q.Scope, Revision: 1},
							Review:   json.RawMessage(`{"scope":"project:A","id":"review","decision":"accept","proposal_id":"deleted"}`)})
					}
				}
				return nil, protocol.NewError("NOT_FOUND", "Missing selected source.")
			})
			if mode == "read failed" {
				if err != wantErr || result.Candidate != nil {
					t.Fatalf("lost operational error: %+v %v", result, err)
				}
				return
			}
			wantBase := map[string]string{"new proposal": "none", "deleted base": "unavailable", "deleted base proposal": "available"}[mode]
			if err != nil || result.Candidate == nil || result.BaseStatus != wantBase || result.ExpectedReviewID != nil ||
				result.Current != nil || result.BaseEvidence != nil || (result.Base != nil) != (wantBase == "available") {
				t.Fatalf("invented history or discarded candidate: %+v %v", result, err)
			}
			raw, err := json.Marshal(result)
			if err != nil || !bytes.Contains(raw, []byte(`"expected_review_id":null`)) {
				t.Fatalf("missing explicit initial review cursor: %s (%v)", raw, err)
			}
		})
	}
}

func TestExplorerReviewCandidateRejectsSubstitutedIdentity(t *testing.T) {
	q := reviewCandidateInput{Scope: "project:A", ProposalID: "pending"}
	for _, mode := range []string{"memory owner", "memory ID", "observation", "candidate owner", "foreign review", "base ordinal", "base owner", "approval owner"} {
		t.Run(mode, func(t *testing.T) {
			h := reviewHistoryFixture(q.ProposalID)
			h.Candidate.Base = &protocol.KnowledgeBase{KnowledgeID: "family", ExpectedRevision: 2}
			base := protocol.KnowledgeReadResult{Revision: protocol.KnowledgeRevision{KnowledgeID: "family", Scope: q.Scope, Revision: 2}}
			want := "INVALID_RESPONSE"
			switch mode {
			case "memory owner":
				h.Memory.Scope = "project:B"
			case "memory ID":
				h.Memory.ID = "different"
			case "observation":
				h.Memory.Type, h.Candidate, want = "observation", nil, "NOT_FOUND"
			case "candidate owner":
				h.Candidate.Scope = "project:B"
			case "foreign review":
				h.Candidate.Reviews = []protocol.QualificationReview{{ID: "secret", ProposalID: q.ProposalID, Scope: "project:B"}}
			case "base ordinal":
				base.Revision.Revision = 3
			case "base owner":
				base.Revision.Scope = "global"
			case "approval owner":
				base.Review = json.RawMessage(`{"scope":"project:B","id":"rev-other","decision":"accept"}`)
			}
			result, err := inspectReviewCandidate(q, func(op string, _ interface{ Validate() error }) (json.RawMessage, error) {
				if op == "history" {
					return json.Marshal(h)
				}
				return json.Marshal(base)
			})
			var pe *protocol.Error
			if !errors.As(err, &pe) || pe.Code != want || result.Candidate != nil || result.Base != nil ||
				result.Current != nil || result.CandidateJSON != "" || result.EvidenceStatus != nil {
				t.Fatalf("returned substituted data: %+v %v", result, err)
			}
		})
	}
}

func TestExplorerReviewCandidateScopeBeforeDatabase(t *testing.T) {
	for _, tc := range []struct {
		scope, id, code string
		models          bool
	}{
		{"project:B", "candidate", "INVALID_SCOPE", false},
		{"global", "candidate", "INVALID_SCOPE", false},
		{"project:A", "candidate", "INVALID_SCOPE", true},
		{"project:A", "", "INVALID_REQUEST", false},
	} {
		v := viewer{binding: binding{Scope: "project:A", IncludeGlobal: true, ModelsOnly: tc.models}}
		got, err := v.reviewCandidate(context.Background(), reviewCandidateInput{Scope: tc.scope, ProposalID: tc.id})
		var pe *protocol.Error
		if got.Candidate != nil || !errors.As(err, &pe) || pe.Code != tc.code {
			t.Errorf("scope %q, id %q, models-only %v: %+v %v", tc.scope, tc.id, tc.models, got, err)
		}
	}
}

func TestExplorerReviewCandidateRefusesChangedDatabase(t *testing.T) {
	// The original database was selected on bootstrap. A new directory now
	// occupies the same workspace path; opening the candidate must catch it
	// before an implicit start or a read of any proposal with a matching ID.
	path := filepath.Join(t.TempDir(), "replacement")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	v := viewer{binding: binding{Scope: "project:A", Session: "reviewer", Database: path}, learningReview: true}
	if err := v.confirmReviewDatabase(strings.Repeat("a", 32)); err != nil {
		t.Fatal(err)
	}
	got, err := v.reviewCandidate(t.Context(), reviewCandidateInput{Scope: v.binding.Scope, ProposalID: "same-proposal"})
	var pe *protocol.Error
	if !errors.As(err, &pe) || pe.Code != "DATABASE_MISMATCH" || got.Candidate != nil {
		t.Fatalf("candidate from replacement database: %+v %v", got, err)
	}
	if files, err := os.ReadDir(path); err != nil || len(files) != 0 {
		t.Fatalf("changed database was opened: %v %v", files, err)
	}
}

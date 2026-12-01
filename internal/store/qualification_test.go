package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const qualificationPolicy = `{"policy_version":"assisted-v1","grants":[{"scope":"project:A","reviewer":"operator","reviewer_origin":"authorized_agent","knowledge_kinds":["lesson","warning"]}]}`

type qualificationFixture struct {
	path                              string
	db                                *Store
	episode, source, report, contrary string
	proposal                          protocol.LearningSubmitRequest
	review                            protocol.KnowledgeQualifyRequest
}

func newQualificationFixture(t *testing.T, customize func(*protocol.LearningSubmitRequest)) qualificationFixture {
	t.Helper()
	q := qualificationFixture{path: filepath.Join(t.TempDir(), "qualification.lbug")}
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if err := os.WriteFile(filepath.Join(filepath.Dir(q.path), "review-policy.json"), []byte(qualificationPolicy), 0600); err != nil {
		t.Fatal(err)
	}
	q.source = candidateEvidenceForTest(t, q.db, "Recorded package output", "tool_result")
	q.report = recordForTest(t, q.db, protocol.RecordRequest{Scope: "project:A", Key: "old", Type: "episodic", Text: "Earlier manual installation succeeded", Source: "Journal"}).ID
	q.contrary = candidateEvidenceForTest(t, q.db, "Reproduction in a development checkout", "user_statement")
	ep, err := q.db.StartExperience(experienceFixture(q.source, q.report, q.contrary))
	if err != nil {
		t.Fatal(err)
	}
	q.episode = ep.ID
	q.proposal = candidateForTest(t, q.db, q.episode, q.report, q.source)
	q.proposal.ContraryEvidenceIDs = []string{q.contrary}
	if customize != nil {
		customize(&q.proposal)
	}
	submit := q.db.SubmitLearning
	if q.proposal.KnowledgeKind == "procedure" {
		submit = q.db.SubmitProcedure
	}
	p, err := submit(q.proposal)
	if err != nil {
		t.Fatal(err)
	}
	q.review = protocol.KnowledgeQualifyRequest{Scope: q.proposal.Scope, Key: "qualification", ProposalID: p.ID, SourceSnapshot: q.proposal.SourceSnapshot,
		ReviewAttribution: protocol.ReviewAttribution{Reviewer: "operator", PolicyVersion: "assisted-v1", ReviewedAt: "2026-11-30T10:00:00-03:00"},
		Decision:          "accept", Rationale: "The observed failures reproduce under the specified conditions."}
	return q
}

func assertQualificationCounts(t *testing.T, db *Store, reviews, revisions int64) {
	t.Helper()
	for _, check := range []struct {
		query string
		count int64
	}{
		{"MATCH (r:Receipt {operation:'knowledge-qualify-v1'}) RETURN count(*);", reviews},
		{"MATCH (r:LearningReview) RETURN count(*);", reviews},
		{"MATCH (h:LearningHead) RETURN count(*);", revisions},
		{"MATCH (v:LearningRevision) RETURN count(*);", revisions},
	} {
		requireSpikeRows(t, db, check.query, nil, []any{check.count})
	}
}

func TestQualificationFirstRevisionAndGuardedReplay(t *testing.T) {
	q := newQualificationFixture(t, func(p *protocol.LearningSubmitRequest) {
		p.AppliesWhen = protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	})
	r := q.review
	wrote, err := q.db.QualifyKnowledge(r)
	if err != nil || wrote.ID == "" || wrote.Replayed {
		t.Fatalf("first acceptance: %+v, %v", wrote, err)
	}
	assertQualificationCounts(t, q.db, 1, 1)
	h := historyForTest(t, q.db, r.Scope, r.ProposalID).Candidate
	if h.Lifecycle != "qualified" || len(h.Reviews) != 1 || h.Reviews[0].ID != wrote.ID || h.Reviews[0].ProposalID != r.ProposalID || h.Reviews[0].ExpectedReviewID != nil ||
		h.Reviews[0].ReviewerOrigin != "authorized_agent" || !slices.Equal(h.Reviews[0].AllowedKinds, []string{"lesson", "warning"}) || h.Reviews[0].AllowedScope != r.Scope {
		t.Fatalf("recorded decision and grant: %+v", h)
	}
	read := protocol.KnowledgeReadRequest{Scope: r.Scope, KnowledgeID: wrote.ID}
	knowledge, err := q.db.ReadKnowledge(read)
	if err != nil {
		t.Fatal(err)
	}
	v := knowledge.Revision
	if knowledge.SupportStatus != "current" || v.KnowledgeID != wrote.ID || v.Revision != 1 || v.Lifecycle != "qualified" || v.KnowledgeKind != q.proposal.KnowledgeKind ||
		v.ApprovedSource != q.proposal.Producer.Source || v.Review != h.Reviews[0].ReviewAttribution || v.Statement != q.proposal.Statement || v.Kind != "knowledge_revision" ||
		!reflect.DeepEqual(v.VerificationRecipe, q.proposal.VerificationRecipe) {
		t.Fatalf("qualified revision: %+v", knowledge)
	}
	for _, tc := range []struct {
		facts protocol.TaskContext
		want  protocol.ConditionState
	}{
		{protocol.TaskContext{}, protocol.ConditionUnknown},
		{protocol.TaskContext{"target.os": "darwin"}, protocol.ConditionMismatch},
		{protocol.TaskContext{"target.os": "linux"}, protocol.ConditionMatch},
	} {
		got, err := protocol.EvaluateConditions(v.AppliesWhen, v.ExcludedWhen, tc.facts)
		if err != nil || got.State != tc.want {
			t.Fatalf("applicability with %+v: %+v, %v", tc.facts, got, err)
		}
	}
	ids := slices.Clone(q.proposal.SupportingEvidenceIDs)
	slices.Sort(ids)
	requireSpikeRows(t, q.db, "MATCH (v:LearningRevision {id:$id})-[edge:LearningSupport]->(e:Memory) RETURN e.id,edge.scope,v.required_support ORDER BY e.id;", map[string]any{"id": wrote.ID}, []any{ids[0], r.Scope, int64(2)}, []any{ids[1], r.Scope, int64(2)})
	replacement := q.proposal
	replacement.Key = "replacement"
	replacement.Base = &protocol.KnowledgeBase{KnowledgeID: wrote.ID, ExpectedRevision: 1}
	replacement.Statement = "Repeat the installation on the affected platform."
	bundle, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: r.Scope, ExperienceID: q.episode, Base: replacement.Base})
	if err != nil {
		t.Fatal(err)
	}
	replacement.SourceSnapshot = bundle.SourceSnapshot
	pending, err := q.db.SubmitLearning(replacement)
	if err != nil {
		t.Fatal(err)
	}
	asFirst := r
	asFirst.Key, asFirst.ProposalID, asFirst.SourceSnapshot = "duplicate-family", pending.ID, replacement.SourceSnapshot
	_, err = q.db.QualifyKnowledge(asFirst)
	requireCode(t, err, "REVIEW_REQUIRED")
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	before := r
	r.ExpectedReviewID = &wrote.ID
	r.Key = "revive"
	_, err = q.db.QualifyKnowledge(r)
	requireCode(t, err, "REVIEW_REQUIRED")
	r.Decision = "narrow"
	_, err = q.db.QualifyKnowledge(r)
	requireCode(t, err, "REVIEW_REQUIRED")
	// A policy change affects new decisions. The historical receipt must
	// resolve without re-running either authorization or source validation.
	if err := os.WriteFile(filepath.Join(filepath.Dir(q.path), "review-policy.json"), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	before.ReviewedAt = "2026-11-30T13:00:00Z"
	if replay, err := q.db.QualifyKnowledge(before); err != nil || replay != (protocol.WriteResult{ID: wrote.ID, Replayed: true}) {
		t.Fatalf("replay after revocation: %+v, %v", replay, err)
	}
	before.Rationale = "Changed intent"
	_, err = q.db.QualifyKnowledge(before)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	assertQualificationCounts(t, q.db, 1, 1)
}

func TestQualificationAlternativeDecisionsAndPredecessor(t *testing.T) {
	q := newQualificationFixture(t, nil)
	r := q.review
	for i, d := range []struct{ decision, state string }{{"dispute", "disputed"}, {"narrow", "needs_revision"}, {"reject", "rejected"}} {
		r.Key, r.Decision = d.decision, d.decision
		wrote, err := q.db.QualifyKnowledge(r)
		if err != nil || wrote.ID == "" || wrote.Replayed {
			t.Fatalf("%s: %+v, %v", d.decision, wrote, err)
		}
		if got, err := q.db.QualifyKnowledge(r); err != nil || got != (protocol.WriteResult{ID: wrote.ID, Replayed: true}) {
			t.Fatalf("duplicate: %+v, %v", got, err)
		}
		h := historyForTest(t, q.db, r.Scope, r.ProposalID).Candidate
		if h.Lifecycle != d.state || len(h.Reviews) != i+1 || h.Reviews[i].ID != wrote.ID || !reflect.DeepEqual(h.Reviews[i].ExpectedReviewID, r.ExpectedReviewID) {
			t.Fatalf("review history: %+v", h)
		}
		stale := r
		stale.Key = "stale-" + r.Key
		_, err = q.db.QualifyKnowledge(stale)
		requireCode(t, err, "STALE_REVISION")
		r.ExpectedReviewID = &wrote.ID
		accept := r
		accept.Key, accept.Decision = "force-accept", "accept"
		_, err = q.db.QualifyKnowledge(accept)
		requireCode(t, err, "REVIEW_REQUIRED")
		assertQualificationCounts(t, q.db, int64(i+1), 0)
	}
}

func TestQualificationVisibleConflictAndSupersession(t *testing.T) {
	for _, tc := range []struct {
		label, decision, winningSide string
		source                       bool
		blocked                      bool
	}{
		{"direct unresolved dispute", "disputed", "", false, true},
		{"superseded candidate", "supersedes", "contrary", false, true},
		{"superseded support", "supersedes", "contrary", true, true},
		{"winning candidate", "supersedes", "supporting", false, false},
		{"different contexts", "different_contexts", "", false, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			q := newQualificationFixture(t, nil)
			// The second claim has no other relation to the episode. A direct
			// review of the candidate cannot have been in its prepared bundle.
			other := recordForTest(t, q.db, protocol.RecordRequest{Scope: q.review.Scope, Key: "opposite", Text: "Different observed result", Source: "Separate trial"})
			highConfidence := 1.0
			link := linkForTest(t, q.db, protocol.LinkRequest{Scope: q.review.Scope, Key: "retrieved", FromID: q.review.ProposalID,
				ToID: q.source, Kind: "related", Weight: 1, Confidence: &highConfidence, Source: "Retrieval feedback"})
			for _, key := range []string{"first-use", "repeated-use"} {
				if _, err := q.db.Feedback(protocol.FeedbackRequest{FeedbackTarget: protocol.FeedbackTarget{Scope: q.review.Scope,
					Key: key, RelationshipID: link.ID, Author: "Producer", Source: "Retrieval"}}); err != nil {
					t.Fatal(err)
				}
			}
			claim := q.review.ProposalID
			if tc.source {
				claim = q.source
			}
			if _, err := q.db.Reconcile(protocol.ReconcileRequest{Key: "resolve", Scope: q.review.Scope, SupportingID: claim, ContraryID: other.ID, Outcome: tc.decision, SupersedingSide: tc.winningSide,
				Text: "Compare installation reports", AppliesWhen: "Dynamic builds", Author: "Operator", Rationale: "Tested separately", Source: "Local review"}); err != nil {
				t.Fatal(err)
			}
			_, err := q.db.QualifyKnowledge(q.review)
			if tc.blocked {
				requireCode(t, err, "REVIEW_REQUIRED")
				assertQualificationCounts(t, q.db, 0, 0)
			} else if err != nil {
				t.Fatalf("expected qualification: %v", err)
			}
		})
	}
}

func TestQualificationStaleInputsAndMissingAuthority(t *testing.T) {
	for _, tc := range []struct {
		label, code string
		change      func(*testing.T, *qualificationFixture)
	}{
		{"wrong scope", "NOT_FOUND", func(t *testing.T, q *qualificationFixture) { q.review.Scope = "project:B" }},
		{"invented reviewer", "REVIEW_REQUIRED", func(t *testing.T, q *qualificationFixture) { q.review.Reviewer = "imaginary" }},
		{"old policy", "REVIEW_REQUIRED", func(t *testing.T, q *qualificationFixture) { q.review.PolicyVersion = "revoked" }},
		{"stale hash", "STALE_SNAPSHOT", func(t *testing.T, q *qualificationFixture) { q.review.SourceSnapshot = strings.Repeat("0", 64) }},
		{"missing source", "STALE_SNAPSHOT", func(t *testing.T, q *qualificationFixture) {
			if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: q.review.Scope, ID: q.report, Key: "remove"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"invalidated source", "STALE_SNAPSHOT", func(t *testing.T, q *qualificationFixture) {
			if _, err := q.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: q.review.Scope, ID: q.contrary, Key: "invalidate"}, Reason: "Report corrected", Source: "Maintainer"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"new attempt", "STALE_SNAPSHOT", func(t *testing.T, q *qualificationFixture) {
			if _, err := q.db.RecordAttempt(protocol.AttemptRecordRequest{Scope: q.review.Scope, Key: "second", ExperienceID: q.episode, Approach: "New installation", EvidenceIDs: []string{q.source}}); err != nil {
				t.Fatal(err)
			}
		}},
		{"missing condition", "REVIEW_REQUIRED", func(t *testing.T, q *qualificationFixture) {
			patchStoredProposal(t, q, func(p *protocol.KnowledgeProposalRecord) { p.AppliesWhen = protocol.Condition{} })
		}},
		{"missing recipe", "REVIEW_REQUIRED", func(t *testing.T, q *qualificationFixture) {
			patchStoredProposal(t, q, func(p *protocol.KnowledgeProposalRecord) { p.VerificationRecipe = []string{} })
		}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			q := newQualificationFixture(t, nil)
			tc.change(t, &q)
			_, err := q.db.QualifyKnowledge(q.review)
			requireCode(t, err, tc.code)
			assertQualificationCounts(t, q.db, 0, 0)
		})
	}
}

func patchStoredProposal(t *testing.T, q *qualificationFixture, change func(*protocol.KnowledgeProposalRecord)) {
	t.Helper()
	params := map[string]any{"id": q.review.ProposalID}
	rows := spikeQuery(t, q.db, "MATCH (m:Memory {id:$id}) RETURN m.candidate_payload;", params)
	var payload protocol.KnowledgeProposalRecord
	if err := json.Unmarshal([]byte(rows[0][0].(string)), &payload); err != nil {
		t.Fatal(err)
	}
	change(&payload)
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	params["payload"] = string(data)
	spikeQuery(t, q.db, "MATCH (m:Memory {id:$id}) SET m.candidate_payload=$payload;", params)
}

func TestQualificationAbortPreservesPendingCandidate(t *testing.T) {
	q := newQualificationFixture(t, nil)
	q.db.BeforeCommit = func() { panic("interrupt review") }
	func() {
		defer func() {
			if got := recover(); got != "interrupt review" {
				t.Fatalf("failed to reach precommit: %v", got)
			}
		}()
		_, _ = q.db.QualifyKnowledge(q.review)
	}()
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	assertQualificationCounts(t, q.db, 0, 0)
	requireSpikeRows(t, q.db, "MATCH ()-[s:LearningSupport]->() RETURN count(*);", nil, []any{int64(0)})
	if h := historyForTest(t, q.db, q.review.Scope, q.review.ProposalID).Candidate; h.Lifecycle != "candidate" || len(h.Reviews) != 0 {
		t.Fatalf("partial review: %+v", h)
	}
	if got, err := q.db.QualifyKnowledge(q.review); err != nil || got.ID == "" || got.Replayed {
		t.Fatalf("retry: %+v, %v", got, err)
	}
}

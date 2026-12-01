package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestReviewMigrationPreservesV10Candidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v10.lbug")
	db := openLearningSpikeDB(t, path)
	for _, migration := range migrations[:10] {
		for _, statement := range migration {
			spikeQuery(t, db, statement, nil)
		}
	}
	spikeQuery(t, db, "MATCH (s:BigBrainSchema) SET s.version='10';", nil)
	ev := candidateEvidenceForTest(t, db, "observed", "tool_result")
	ep, err := db.StartExperience(experienceFixture(ev))
	if err != nil {
		t.Fatal(err)
	}
	request := candidateForTest(t, db, ep.ID, ev)
	saved, err := db.SubmitLearning(request)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	h := historyForTest(t, db, request.Scope, saved.ID)
	if h.Candidate == nil || len(h.Candidate.Reviews) != 0 || h.Candidate.Lifecycle != "candidate" || !reflect.DeepEqual(h.Candidate.KnowledgeProposalRecord, request.Record(saved.ID)) {
		t.Fatalf("v10 candidate changed on migration: %+v", h)
	}
	if replay, err := db.SubmitLearning(request); err != nil || !replay.Replayed || replay.ID != saved.ID {
		t.Fatalf("v10 candidate receipt changed on migration: %+v, %v", replay, err)
	}
}

func TestCandidateHistoryBoundsIncludeLatestDecision(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "bounded.lbug"), raceSafeMaxDBSize)
	const scope = "project:A"
	const proposal = "pending"
	var entries [][]string
	for i := 1; i <= 101; i++ {
		id := strconv.Itoa(i)
		decision := "narrow"
		if i == 101 {
			decision = "reject"
		}
		r := protocol.QualificationReview{ID: id, Scope: scope, Decision: decision}
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		previous := ""
		if i > 1 {
			previous = strconv.Itoa(i - 1)
		}
		entries = append(entries, []string{id, previous, decision, string(raw)})
	}
	spikeQuery(t, db, `UNWIND CAST($entries AS STRING[][]) AS e CREATE (:LearningReview {scope:$scope,id:e[1],proposal_id:$p,
previous_id:CASE WHEN e[2]='' THEN NULL ELSE e[2] END,decision:e[3],payload:e[4]});`, map[string]any{"entries": entries, "scope": scope, "p": proposal})
	for _, all := range []bool{true, false} {
		h := &protocol.CandidateHistory{KnowledgeProposalRecord: protocol.KnowledgeProposalRecord{ID: proposal, KnowledgeProposal: protocol.KnowledgeProposal{Scope: scope}}}
		if err := db.readCandidateReviews(h, "101", all); err != nil {
			t.Fatal(err)
		}
		if h.Lifecycle != "rejected" || h.ReviewsTruncated != all || len(h.Reviews) == 0 || h.Reviews[len(h.Reviews)-1].ID != "101" {
			t.Fatalf("current review, all=%v: %+v", all, h)
		}
		if all && (len(h.Reviews) != 100 || h.Reviews[0].ID != "2") || !all && len(h.Reviews) != 1 {
			t.Fatalf("review bounds, all=%v: %d", all, len(h.Reviews))
		}
	}
}

func TestReadQualifiedKnowledgeAndRedactProposal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "knowledge.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	if err := os.WriteFile(filepath.Join(dir, "review-policy.json"), []byte(`{"policy_version":"assisted-v1","grants":[{"scope":"project:A","reviewer":"operator","reviewer_origin":"authorized_agent","knowledge_kinds":["lesson","warning"]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	const scope = "project:A"
	source := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Type: "episodic", Key: "observed", Text: "Measured relocation result", Source: "Manual trial"}).ID
	tool := candidateEvidenceForTest(t, db, "tool", "tool_result")
	ep, err := db.StartExperience(experienceFixture(source, tool))
	if err != nil {
		t.Fatal(err)
	}
	request := candidateForTest(t, db, ep.ID, source, tool)
	proposal, err := db.SubmitLearning(request)
	if err != nil {
		t.Fatal(err)
	}
	qualify := protocol.KnowledgeQualifyRequest{Scope: scope, Key: "approve", ProposalID: proposal.ID, SourceSnapshot: request.SourceSnapshot, Decision: "accept", Rationale: "Both trials observed the same result",
		ReviewAttribution: protocol.ReviewAttribution{Reviewer: "operator", PolicyVersion: "assisted-v1", ReviewedAt: "2026-11-30T12:00:00Z"}}
	accepted, err := db.QualifyKnowledge(qualify)
	if err != nil {
		t.Fatal(err)
	}
	read := protocol.KnowledgeReadRequest{Scope: scope, KnowledgeID: accepted.ID}
	current, err := db.ReadKnowledge(read)
	if err != nil || current.SupportStatus != "current" || current.Revision.Revision != 1 || current.Revision.Lifecycle != "qualified" || current.Revision.Statement != request.Statement || !bytes.Contains(current.Review, []byte(proposal.ID)) {
		t.Fatalf("current revision: %+v, %v", current, err)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	read.Revision = new(int64(1))
	exact, err := db.ReadKnowledge(read)
	if err != nil || !reflect.DeepEqual(exact, current) {
		t.Fatalf("exact read after restart: %+v, %v", exact, err)
	}
	missing := read
	missing.Revision = new(int64(2))
	_, absent := db.ReadKnowledge(missing)
	missing.Revision, missing.Scope, missing.IncludeGlobal = nil, "project:B", true
	_, hidden := db.ReadKnowledge(missing)
	requireCode(t, absent, "NOT_FOUND")
	requireCode(t, hidden, "NOT_FOUND")
	if hidden.Error() != absent.Error() {
		t.Fatal("hidden revision exposed existence")
	}
	for _, op := range []string{"invalidate", "delete"} {
		var err error
		if op == "invalidate" {
			_, err = db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, ID: source, Key: "invalidate"}, Source: "Reviewer", Reason: "Wrong host"})
		} else {
			_, err = db.Delete(protocol.MemoryWriteRequest{Scope: scope, ID: source, Key: "erase-source"})
		}
		if err != nil {
			t.Fatal(err)
		}
		after, err := db.ReadKnowledge(read)
		if err != nil || after.SupportStatus != "stale" || !reflect.DeepEqual(after.Revision, current.Revision) {
			t.Fatalf("%s source changed immutable knowledge or left current support: %+v, %v", op, after, err)
		}
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, ID: proposal.ID, Key: "erase-proposal"}); err != nil {
		t.Fatal(err)
	}
	retained, err := db.ReadKnowledge(read)
	if err != nil || !reflect.DeepEqual(retained.Revision, current.Revision) || bytes.Contains(retained.Review, []byte(proposal.ID)) || !bytes.Contains(retained.Review, []byte("authorized_agent")) {
		t.Fatalf("accepted revision or redacted grant: %+v, %v", retained, err)
	}
	if got, err := db.QualifyKnowledge(qualify); err != nil || !got.Replayed || got.ID != accepted.ID {
		t.Fatalf("accepted receipt: %+v, %v", got, err)
	}
}

func TestReadCandidateReviewChainAndTombstones(t *testing.T) {
	dir := t.TempDir()
	db := openTestStoreWithMaxDBSize(t, filepath.Join(dir, "reviews.lbug"), raceSafeMaxDBSize)
	if err := os.WriteFile(filepath.Join(dir, "review-policy.json"), []byte(`{"policy_version":"assisted-v1","grants":[{"scope":"project:A","reviewer":"operator","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	ev := candidateEvidenceForTest(t, db, "trial", "tool_result")
	ep, err := db.StartExperience(experienceFixture(ev))
	if err != nil {
		t.Fatal(err)
	}
	req := candidateForTest(t, db, ep.ID, ev)
	candidate, err := db.SubmitLearning(req)
	if err != nil {
		t.Fatal(err)
	}
	var previous *string
	var bodies []protocol.KnowledgeQualifyRequest
	var ids []string
	for _, transition := range []struct{ decision, state string }{{"narrow", "needs_revision"}, {"dispute", "disputed"}, {"reject", "rejected"}} {
		r := protocol.KnowledgeQualifyRequest{Scope: req.Scope, Key: transition.decision, ProposalID: candidate.ID, SourceSnapshot: req.SourceSnapshot, Decision: transition.decision, ExpectedReviewID: previous, Rationale: "Require a broader trial",
			ReviewAttribution: protocol.ReviewAttribution{Reviewer: "operator", PolicyVersion: "assisted-v1", ReviewedAt: "2026-11-30T12:00:00Z"}}
		got, err := db.QualifyKnowledge(r)
		if err != nil {
			t.Fatal(err)
		}
		previous = new(got.ID)
		ids = append(ids, got.ID)
		bodies = append(bodies, r)
		c := historyForTest(t, db, req.Scope, candidate.ID).Candidate
		if c.Lifecycle != transition.state || c.ReviewsTruncated || len(c.Reviews) != len(ids) {
			t.Fatalf("review history: %+v", c)
		}
		for i, review := range c.Reviews {
			if review.ID != ids[i] || review.ProposalID != candidate.ID || !reflect.DeepEqual(review.ExpectedReviewID, bodies[i].ExpectedReviewID) {
				t.Fatal("review chain lost its recorded predecessor")
			}
		}
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: req.Scope, Key: "erase", ID: candidate.ID}); err != nil {
		t.Fatal(err)
	}
	for _, r := range bodies {
		_, err := db.QualifyKnowledge(r)
		requireCode(t, err, "RESOURCE_DELETED")
	}
	requireSpikeRows(t, db, "MATCH (r:LearningReview) RETURN count(r);", nil, []any{int64(0)})
}

func TestReadLegacyGlobalKnowledgeUsesPublicProjection(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "public.lbug"), raceSafeMaxDBSize)
	public := protocol.KnowledgeRevision{Scope: "global", KnowledgeID: "shared", Revision: 1, KnowledgeKind: "lesson", Kind: "knowledge_revision", ContractVersion: 1, Lifecycle: "qualified", Statement: "Approved text", Review: protocol.ReviewAttribution{Reviewer: "Public reviewer", ReviewedAt: "2026-11-30T12:00:00Z", PolicyVersion: "public-v1"}}
	payload, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	spikeQuery(t, db, "CREATE (:LearningHead {knowledge_id:'shared',scope:'global',revision:1});", nil)
	spikeQuery(t, db, "CREATE (:LearningRevision {id:'shared',knowledge_id:'shared',scope:'global',revision:1,lifecycle:'qualified',required_support:0,payload:$payload});", map[string]any{"payload": string(payload)})
	spikeQuery(t, db, "CREATE (:LearningReview {id:'shared',scope:'project:A',proposal_id:'private-source',decision:'accept',payload:'private-only-grant'});", nil)
	r := protocol.KnowledgeReadRequest{Scope: "project:B", KnowledgeID: "shared"}
	_, err = db.ReadKnowledge(r)
	requireCode(t, err, "NOT_FOUND")
	r.IncludeGlobal = true
	got, err := db.ReadKnowledge(r)
	if err != nil || got.SupportStatus != "unknown" || !bytes.Contains(got.Review, []byte("Public reviewer")) || bytes.Contains(got.Review, []byte("private")) {
		t.Fatalf("global projection: %+v, %v", got, err)
	}
	spikeQuery(t, db, "MATCH (v:LearningRevision {id:'shared'}) SET v.payload='{}';", nil)
	got, err = db.ReadKnowledge(r)
	if err != nil || got.Review != nil || got.SupportStatus != "unknown" || got.Revision.KnowledgeID != "shared" {
		t.Fatalf("legacy knowledge invented review: %+v, %v", got, err)
	}

	// A public read of an oversized import retains its scoped identity and
	// unknown status without transferring the payload to the Go process.
	spikeQuery(t, db, "MATCH (v:LearningRevision {id:'shared'}) SET v.payload=$raw;", map[string]any{"raw": string(bytes.Repeat([]byte("x"), protocol.MaxLearningBytes+1))})
	oversized, err := db.ReadKnowledge(r)
	if err != nil || oversized.SupportStatus != "unknown" || oversized.Revision.KnowledgeID != "shared" ||
		oversized.Revision.Statement != "" || oversized.Review != nil {
		t.Fatalf("unexpected projection for oversized public import: %+v, %v", oversized, err)
	}

	// Importers can encounter a public row with a malformed open JSON
	// operand or with a payload that still belongs to a private project.
	for _, scope := range []string{"global", "project:A"} {
		public.Scope = scope
		public.AppliesWhen = protocol.Condition{Field: "target.os", Op: "eq", Value: map[string]any{"private_source_id": "private-origin-01"}}
		if scope == "project:A" {
			public.Statement = "Private origin statement"
		}
		raw, err := json.Marshal(public)
		if err != nil {
			t.Fatal(err)
		}
		spikeQuery(t, db, "MATCH (v:LearningRevision {id:'shared'}) SET v.payload=$raw;", map[string]any{"raw": string(raw)})
		got, err := db.ReadKnowledge(r)
		if err != nil {
			t.Fatal(err)
		}
		view, err := json.Marshal(got)
		if err != nil || got.SupportStatus != "unknown" || bytes.Contains(view, []byte("private-origin-01")) || bytes.Contains(view, []byte("Private origin statement")) {
			t.Fatalf("foreign or unvalidated value in public read: %s, %v", view, err)
		}
		if scope == "project:A" && (got.Review != nil || got.Revision.Review.Reviewer != "") {
			t.Fatal("private approval appeared in public read")
		}
	}
}

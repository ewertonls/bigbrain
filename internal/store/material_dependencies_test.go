package store

import (
	"encoding/json"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Review a proposal after an effective assessment exists. Its verification
// cites both a proposal original and a separate proof. Its utility cites a
// different original outside the proposal.
func reviewedAssessment(t *testing.T) (qualificationFixture, string, protocol.OutcomeAssessRequest, string, string, string) {
	t.Helper()
	q := newQualificationFixture(t, nil)
	extra := candidateEvidenceForTest(t, q.db, "Second observation of this check", "user_statement")
	other := candidateEvidenceForTest(t, q.db, "Unrelated utility remark", "user_statement")
	r := protocol.OutcomeAssessRequest{Scope: q.review.Scope, Key: "material-outcome", TargetKind: "experience", TargetID: q.episode, ExecutionID: "first", Result: "failure",
		Verification: protocol.Verification{Kind: "user_attestation", Assessor: "operator", CheckDescription: "Installation observed", EvidenceIDs: []string{q.contrary, extra}},
		Utility:      "unknown", UtilityEvidenceIDs: []string{other}, ObservedAt: "2026-11-30T10:00:00Z"}
	outcome, err := q.db.AssessOutcome(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: r.Scope, ExperienceID: q.episode})
	if err != nil {
		t.Fatal(err)
	}
	q.proposal.SourceSnapshot, q.proposal.Key = b.SourceSnapshot, "proposal-with-verification"
	p, err := q.db.SubmitLearning(q.proposal)
	if err != nil {
		t.Fatal(err)
	}
	q.review.ProposalID, q.review.SourceSnapshot = p.ID, b.SourceSnapshot
	w, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	return q, w.ID, r, outcome.ID, extra, other
}

func assertMaterialStatus(t *testing.T, db *Store, family, want string) {
	t.Helper()
	r, err := db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: "project:A", KnowledgeID: family})
	if err != nil || r.SupportStatus != want {
		t.Fatalf("read %s: support=%q, want %q, error=%v", family, r.SupportStatus, want, err)
	}
}

func TestReadMaterialDimensionsAfterErasure(t *testing.T) {
	q, family, _, outcome, proof, other := reviewedAssessment(t)
	params := map[string]any{"id": family}
	requireSpikeRows(t, q.db, `MATCH(v:LearningRevision{id:$id})-[a:LearningAssessmentSupport]->(o:LearningOutcome)
RETURN o.id,a.verification_count,a.utility_count,v.required_contrary,v.required_assessments;`, params, []any{outcome, int64(2), nil, int64(1), int64(1)})
	remove := func(key, id string) {
		t.Helper()
		_, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: q.review.Scope, Key: key, ID: id})
		if err != nil {
			t.Fatal(err)
		}
	}
	remove("remove-draft", q.review.ProposalID)
	remove("remove-utility", other)
	assertMaterialStatus(t, q.db, family, "current")
	requireSpikeRows(t, q.db, `MATCH(v:LearningRevision{id:$id})-[:LearningCounterevidence]->(m:Memory) RETURN m.id;`, params, []any{q.contrary})
	// Even a newly reviewed proposal can use intact verification independently
	// of the erased, unrelated utility dimension.
	bundle, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: q.review.Scope, ExperienceID: q.episode})
	if err != nil {
		t.Fatal(err)
	}
	second := q.proposal
	second.SourceSnapshot, second.Key = bundle.SourceSnapshot, "fresh-verified-dimension"
	proposed, err := q.db.SubmitLearning(second)
	if err != nil {
		t.Fatal(err)
	}
	review := q.review
	review.SourceSnapshot, review.Key, review.ProposalID = bundle.SourceSnapshot, "review-intact-dimension", proposed.ID
	again, err := q.db.QualifyKnowledge(review)
	if err != nil {
		t.Fatal(err)
	}
	assertMaterialStatus(t, q.db, again.ID, "current")
	remove("remove-proof", proof)
	spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id}) SET v.material_stale=NULL;`, params)
	assertMaterialStatus(t, q.db, family, "stale")
	b, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: q.review.Scope, ExperienceID: q.episode, Base: &protocol.KnowledgeBase{KnowledgeID: family, ExpectedRevision: 1}})
	if err != nil {
		t.Fatal(err)
	}
	status := ""
	for _, raw := range b.Records {
		var record struct {
			ID, Kind string
			Status   string `json:"support_status"`
		}
		if err := json.Unmarshal(raw, &record); err != nil {
			t.Fatal(err)
		}
		if record.Kind == "knowledge_revision" && record.ID == family {
			status = record.Status
		}
	}
	if status != "stale" {
		t.Fatalf("base revision in prepared bundle has support %q", status)
	}
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	assertMaterialStatus(t, q.db, family, "stale")
}

func TestBackfillMaterialAtApprovalAfterCorrection(t *testing.T) {
	q, family, r, previous, _, _ := reviewedAssessment(t)
	params := map[string]any{"id": family}
	unrelated := r
	unrelated.Key, unrelated.ExecutionID = "new-run", "second"
	if _, err := q.db.AssessOutcome(unrelated); err != nil {
		t.Fatal(err)
	}
	assertMaterialStatus(t, q.db, family, "current")
	// An unbound assessment with an ambiguous server timestamp cannot make
	// the precisely dated material judgment unknowable during upgrade.
	tied := r
	tied.Key, tied.ExecutionID, tied.Verification.Kind = "unrelated-tie", "third", "agent_assertion"
	tied.Verification.EvidenceIDs = []string{candidateEvidenceForTest(t, q.db, "Unrelated outcome observation", "user_statement")}
	result, err := q.db.AssessOutcome(tied)
	if err != nil {
		t.Fatal(err)
	}
	spikeQuery(t, q.db, `MATCH(o:LearningOutcome{id:$outcome}),(r:LearningReview{id:$id}) SET o.recorded_at=r.recorded_at;`, map[string]any{"outcome": result.ID, "id": family})
	r.Key, r.Result, r.SupersedesAssessmentID = "correct-first", "partial", &previous
	if _, err := q.db.AssessOutcome(r); err != nil {
		t.Fatal(err)
	}
	spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id}) SET v.material_stale=NULL;`, params)
	assertMaterialStatus(t, q.db, family, "stale")

	// Present the same surviving v15 graph the migration receives.
	spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id})-[a:LearningAssessmentSupport]->() DELETE a;`, params)
	spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id})-[c:LearningCounterevidence]->() DELETE c;`, params)
	spikeQuery(t, q.db, `MATCH (o:LearningOutcome) SET o.original_verification_evidence_count=NULL;`, nil)
	spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id}) SET v.required_contrary=NULL,v.required_assessments=NULL;`, params)
	assertMaterialStatus(t, q.db, family, "unknown")
	if err := q.db.backfillMaterialDependencies(); err != nil {
		t.Fatal(err)
	}
	requireSpikeRows(t, q.db, `MATCH(v:LearningRevision{id:$id})-[a:LearningAssessmentSupport]->(o:LearningOutcome)
RETURN o.id,a.verification_count,a.utility_count;`, params, []any{previous, int64(2), nil})
	assertMaterialStatus(t, q.db, family, "stale")
}

func TestOldRedactedAssessmentCannotSupplyCompleteProof(t *testing.T) {
	q, family, _, outcome, proof, _ := reviewedAssessment(t)
	spikeQuery(t, q.db, `MATCH (o:LearningOutcome{id:$outcome}) SET o.original_verification_evidence_count=NULL;`, map[string]any{"outcome": outcome})
	if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: q.review.Scope, Key: "redact-proof", ID: proof}); err != nil {
		t.Fatal(err)
	}
	b, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: q.review.Scope, ExperienceID: q.episode})
	if err != nil {
		t.Fatal(err)
	}
	p := q.proposal
	p.SourceSnapshot, p.Key = b.SourceSnapshot, "fresh-after-redaction"
	pending, err := q.db.SubmitLearning(p)
	if err != nil {
		t.Fatal(err)
	}
	review := q.review
	review.ProposalID, review.SourceSnapshot, review.Key = pending.ID, b.SourceSnapshot, "reapprove-partial-proof"
	_, err = q.db.QualifyKnowledge(review)
	requireCode(t, err, "STALE_SNAPSHOT")
	requireSpikeRows(t, q.db, `MATCH(r:Receipt{key:$key}) RETURN count(*);`, map[string]any{"key": review.Key}, []any{int64(0)})

	params := map[string]any{"id": family}
	spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id})-[a:LearningAssessmentSupport]->() DELETE a;`, params)
	spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id})-[c:LearningCounterevidence]->() DELETE c;`, params)
	spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id}) SET v.material_stale=NULL,v.required_contrary=NULL,v.required_assessments=NULL;`, params)
	if err := q.db.backfillMaterialDependencies(); err != nil {
		t.Fatal(err)
	}
	assertMaterialStatus(t, q.db, family, "unknown")
}

package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func pendingProcedure(t *testing.T) qualificationFixture {
	t.Helper()
	// Use the documented instance with ordered steps, two typed parameters
	// and checks, just as a synthesizer could submit it.
	data, err := os.ReadFile("../../docs/intelligence/contracts/examples/procedure.json")
	if err != nil {
		t.Fatal(err)
	}
	var procedure protocol.Procedure
	if err := json.Unmarshal(data, &procedure); err != nil {
		t.Fatal(err)
	}
	return newQualificationFixture(t, func(p *protocol.LearningSubmitRequest) {
		p.KnowledgeKind, p.Procedure = "procedure", &procedure
	})
}

func grantProcedure(t *testing.T, q qualificationFixture) {
	t.Helper()
	data := strings.Replace(qualificationPolicy, `"lesson","warning"`, `"procedure"`, 1)
	if err := os.WriteFile(q.db.reviewPolicyPath, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestProcedureReviewRevisionRestoreAndTombstones(t *testing.T) {
	q := pendingProcedure(t)
	_, err := q.db.SubmitLearning(q.proposal)
	requireCode(t, err, "INVALID_REQUEST")
	lesson := q.proposal
	lesson.KnowledgeKind, lesson.Procedure = "lesson", nil
	_, err = q.db.SubmitProcedure(lesson)
	requireCode(t, err, "INVALID_REQUEST")
	_, err = q.db.SubmitLearning(lesson)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	_, err = q.db.QualifyKnowledge(q.review)
	requireCode(t, err, "REVIEW_REQUIRED")
	grantProcedure(t, q)
	family, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if got, err := q.db.SubmitProcedure(q.proposal); err != nil || !got.Replayed || got.ID != q.review.ProposalID {
		t.Fatalf("submission replay: %+v, %v", got, err)
	}
	history := historyForTest(t, q.db, q.review.Scope, q.review.ProposalID)
	if c := history.Candidate; c == nil || c.Lifecycle != "qualified" || !reflect.DeepEqual(c.Procedure, q.proposal.Procedure) ||
		len(c.Reviews) != 1 || !reflect.DeepEqual(c.Reviews[0].AllowedKinds, []string{"procedure"}) {
		t.Fatalf("candidate and its attributed grant: %+v", history.Candidate)
	}
	_, err = q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: "project:B", KnowledgeID: family.ID, IncludeGlobal: true})
	requireCode(t, err, "NOT_FOUND")
	edit := q.proposal
	revised := *q.proposal.Procedure
	revised.Steps = append([]protocol.ProcedureStep{}, revised.Steps...)
	revised.Steps[0].OnFailure = "Retain stderr and reproduce the original failure."
	edit.Procedure = &revised
	_, err = q.db.SubmitProcedure(edit)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	edit.Key, edit.Base = "edit-procedure", &protocol.KnowledgeBase{KnowledgeID: family.ID, ExpectedRevision: 1}
	prepare := protocol.LearningPrepareRequest{Scope: edit.Scope, ExperienceID: edit.ExperienceID, Base: edit.Base}
	b, err := q.db.PrepareLearning(prepare)
	if err != nil || b.Truncated {
		t.Fatalf("prepare edit: %v, %v", b.Truncated, err)
	}
	edit.SourceSnapshot = b.SourceSnapshot
	candidate, err := q.db.SubmitProcedure(edit)
	if err != nil {
		t.Fatal(err)
	}
	change := protocol.KnowledgeReviseRequest{Scope: edit.Scope, Key: "accept-procedure-edit", KnowledgeID: family.ID,
		ExpectedRevision: 1, Review: q.review.ReviewAttribution, ProposalID: &candidate.ID, SourceSnapshot: edit.SourceSnapshot}
	if _, err := q.db.ReviseKnowledge(change); err != nil {
		t.Fatal(err)
	}
	restore := restoreRequest(t, q, family.ID, 2, 1, "restore-procedure")
	if _, err := q.db.ReviseKnowledge(restore); err != nil {
		t.Fatal(err)
	}
	for i, want := range []*protocol.Procedure{q.proposal.Procedure, &revised, q.proposal.Procedure} {
		ordinal := int64(i + 1)
		k, err := q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: edit.Scope, KnowledgeID: family.ID, Revision: &ordinal})
		if err != nil || k.Revision.Revision != ordinal || k.SupportStatus != "current" || k.Review == nil || !reflect.DeepEqual(k.Revision.Procedure, want) {
			t.Fatalf("historical review %d: %+v, %v", ordinal, k, err)
		}
	}
	requireSpikeRows(t, q.db, "MATCH(v:LearningRevision{knowledge_id:$id}) RETURN v.is_procedure ORDER BY v.revision;", map[string]any{"id": family.ID},
		[]any{true}, []any{true}, []any{true})
	// An application can identify the exact superseded procedure the actor saw.
	attempt, err := q.db.RecordAttempt(protocol.AttemptRecordRequest{Scope: edit.Scope, Key: "consumer", ExperienceID: q.episode, Approach: "Use the recorded check", EvidenceIDs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	seen := protocol.ApplicationRecordRequest{Scope: edit.Scope, Key: "exposure", ApplicationID: "local-use", ExperienceID: q.episode,
		AttemptID: attempt.ID, KnowledgeID: family.ID, KnowledgeRevision: 2, State: "seen", RecordedAt: "2026-11-30T10:00:00Z", ContextFingerprint: "consumer", TransitionReason: "Viewed previous procedure."}
	event, err := q.db.RecordApplication(seen)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: edit.Scope, ID: family.ID, Key: "erase-family"}); err != nil {
		t.Fatal(err)
	}
	_, err = q.db.ReviseKnowledge(restore)
	requireCode(t, err, "RESOURCE_DELETED")
	_, err = q.db.ReviseKnowledge(change)
	requireCode(t, err, "RESOURCE_DELETED")
	_, err = q.db.QualifyKnowledge(q.review)
	requireCode(t, err, "RESOURCE_DELETED")
	_, err = q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: edit.Scope, KnowledgeID: family.ID})
	requireCode(t, err, "NOT_FOUND")
	app, err := q.db.ReadApplication(protocol.ApplicationReadRequest{Scope: edit.Scope, EventID: event.ID})
	if err != nil || len(app.Events) != 1 || !app.Events[0].Current || app.Events[0].KnowledgeRevision != 2 || app.Events[0].KnowledgeID != family.ID {
		t.Fatalf("retained application: %+v %v", app, err)
	}
	for _, entry := range []struct {
		req protocol.LearningSubmitRequest
		id  string
	}{{q.proposal, q.review.ProposalID}, {edit, candidate.ID}} {
		if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: edit.Scope, ID: entry.id, Key: "erase-" + entry.id}); err != nil {
			t.Fatal(err)
		}
		_, err = q.db.SubmitProcedure(entry.req)
		requireCode(t, err, "RESOURCE_DELETED")
	}
}

func TestProcedureMigrationAndDamagedImports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v18.lbug")
	db := openLearningSpikeDB(t, path)
	for _, migration := range migrations[:18] {
		for _, stmt := range migration {
			spikeQuery(t, db, stmt, nil)
		}
	}
	spikeQuery(t, db, "MATCH(s:BigBrainSchema) SET s.version='18';", nil)
	spikeQuery(t, db, `CREATE (:LearningHead {scope:'project:A',knowledge_id:'old',revision:1}),
(:LearningRevision{id:'old',knowledge_id:'old',scope:'project:A',revision:1,lifecycle:'qualified',payload:'{"statement":"historical text"}'});`, nil)
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	requireSpikeRows(t, db, "MATCH(v:LearningRevision{id:'old'}) RETURN v.is_procedure;", nil, []any{false})
	k, err := db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: "project:A", KnowledgeID: "old"})
	if err != nil || k.Revision.Statement != "historical text" || k.Revision.Procedure != nil || k.SupportStatus != "unknown" {
		t.Fatalf("migrated partial record: %+v, %v", k, err)
	}

	q := pendingProcedure(t)
	grantProcedure(t, q)
	family, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	params := map[string]any{"id": family.ID}
	payload := spikeQuery(t, q.db, "MATCH(v:LearningRevision{id:$id}) RETURN v.payload;", params)[0][0].(string)
	for _, tc := range []struct {
		marker bool
		raw    string
	}{
		{false, payload},
		{true, strings.Replace(payload, `"procedure":{`, `"procedure":{"unsupported":true,`, 1)},
		{true, `{"knowledge_kind":"procedure"}`},
		{true, `{"knowledge_kind":"warning"}`},
		{true, "{"},
		{true, strings.Repeat("x", protocol.MaxLearningBytes+1)},
	} {
		params["raw"], params["marker"] = tc.raw, tc.marker
		spikeQuery(t, q.db, "MATCH(v:LearningRevision{id:$id}) SET v.payload=$raw,v.is_procedure=$marker;", params)
		got, err := q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: q.review.Scope, KnowledgeID: family.ID})
		if err != nil || got.Review != nil || got.SupportStatus != "unknown" || got.Revision.Procedure != nil || got.Revision.Kind != "" {
			t.Fatalf("damaged import exposed a reviewed procedure: %+v, %v", got, err)
		}
		base := protocol.KnowledgeBase{KnowledgeID: family.ID, ExpectedRevision: 1}
		_, err = q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: q.review.Scope, ExperienceID: q.episode, Base: &base})
		requireCode(t, err, "REVIEW_REQUIRED")
		_, err = q.db.reviewedRevisionForChange(q.review.Scope, base, "qualified")
		requireCode(t, err, "REVIEW_REQUIRED")
	}
}

func TestProcedureApprovalBindsBodyAfterProposalErasure(t *testing.T) {
	q := pendingProcedure(t)
	grantProcedure(t, q)
	wrote, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	read := protocol.KnowledgeReadRequest{Scope: q.review.Scope, KnowledgeID: wrote.ID}
	k, err := q.db.ReadKnowledge(read)
	if err != nil || k.SupportStatus != "current" || k.Revision.Procedure == nil {
		t.Fatalf("qualified procedure: %+v, %v", k, err)
	}
	params := map[string]any{"id": wrote.ID}
	rawReview := spikeQuery(t, q.db, "MATCH(r:LearningReview{id:$id}) RETURN r.payload;", params)[0][0].(string)
	var review protocol.QualificationReview
	if err := json.Unmarshal([]byte(rawReview), &review); err != nil {
		t.Fatal(err)
	}
	digest, err := procedureReviewDigest(k.Revision, review)
	if err != nil {
		t.Fatal(err)
	}
	requireSpikeRows(t, q.db, "MATCH(r:LearningReview{id:$id}) RETURN r.procedure_digest;", params, []any{digest})
	original := spikeQuery(t, q.db, "MATCH(v:LearningRevision{id:$id}) RETURN v.payload;", params)[0][0].(string)
	body := k.Revision
	body.Procedure.Steps[0].StopWhen = "Stop when the executable reports success."
	altered, err := protocol.CanonicalLearningJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	body.KnowledgeKind, body.Procedure = "warning", nil
	lesson, err := protocol.CanonicalLearningJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	base := protocol.KnowledgeBase{KnowledgeID: wrote.ID, ExpectedRevision: 1}
	for _, erased := range []bool{false, true} {
		if erased {
			if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: q.review.Scope, Key: "erase-draft-only", ID: q.review.ProposalID}); err != nil {
				t.Fatal(err)
			}
		}
		set := func(marker bool, payload string) {
			t.Helper()
			params["marker"], params["payload"] = marker, payload
			spikeQuery(t, q.db, "MATCH(v:LearningRevision{id:$id}) SET v.is_procedure=$marker,v.payload=$payload;", params)
		}
		for _, damaged := range []struct {
			marker  bool
			payload string
		}{{true, string(altered)}, {false, string(lesson)}} {
			set(damaged.marker, damaged.payload)
			actual, err := q.db.ReadKnowledge(read)
			if err != nil || actual.SupportStatus != "unknown" || actual.Review != nil || actual.Revision.Procedure != nil || actual.Revision.Statement != "" {
				t.Fatalf("erased=%v: changed revision exposed: %+v %v", erased, actual, err)
			}
			_, err = q.db.reviewedRevisionForChange(read.Scope, base, "qualified")
			requireCode(t, err, "REVIEW_REQUIRED")
			_, err = q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: read.Scope, ExperienceID: q.episode, Base: &base})
			requireCode(t, err, "REVIEW_REQUIRED")
		}
		set(true, original)
		var missing map[string]json.RawMessage
		if err := json.Unmarshal([]byte(rawReview), &missing); err != nil {
			t.Fatal(err)
		}
		delete(missing, "source_snapshot")
		missingRaw, err := json.Marshal(missing)
		if err != nil {
			t.Fatal(err)
		}
		replaced := strings.Replace(rawReview, review.SourceSnapshot, strings.Repeat("a", 64), 1)
		for _, damagedReview := range []string{string(missingRaw), replaced} {
			params["approval"] = damagedReview
			spikeQuery(t, q.db, "MATCH(a:LearningReview{id:$id}) SET a.payload=$approval;", params)
			actual, err := q.db.ReadKnowledge(read)
			if err != nil || actual.Review != nil || actual.Revision.Procedure != nil || actual.SupportStatus != "unknown" {
				t.Fatalf("erased=%v: altered approval exposed: %+v %v", erased, actual, err)
			}
		}
		params["approval"] = rawReview
		spikeQuery(t, q.db, "MATCH(a:LearningReview{id:$id}) SET a.payload=$approval;", params)
		verified, err := q.db.ReadKnowledge(read)
		if err != nil || verified.SupportStatus != "current" || !reflect.DeepEqual(verified.Revision.Procedure, q.proposal.Procedure) {
			t.Fatalf("erased=%v: retained approval of exact steps: %+v %v", erased, verified, err)
		}
	}
}

func TestProcedureSupportTracksAssessmentCorrection(t *testing.T) {
	q := pendingProcedure(t)
	grantProcedure(t, q)
	r := protocol.OutcomeAssessRequest{Scope: q.review.Scope, Key: "checked-installation", TargetKind: "experience",
		TargetID: q.episode, ExecutionID: "isolated-run", Result: "failure", ObservedAt: "2026-11-30T10:00:00Z",
		Verification: protocol.Verification{Kind: "user_attestation", Assessor: "operator", CheckDescription: "Observed the clean installation", EvidenceIDs: []string{q.contrary}},
		Utility:      "unknown", UtilityEvidenceIDs: []string{}}
	first, err := q.db.AssessOutcome(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: r.Scope, ExperienceID: q.episode})
	if err != nil || b.Truncated {
		t.Fatalf("prepare environment: truncated=%v %v", b.Truncated, err)
	}
	draft := q.proposal
	draft.Key, draft.SourceSnapshot = "procedure-with-check", b.SourceSnapshot
	p, err := q.db.SubmitProcedure(draft)
	if err != nil {
		t.Fatal(err)
	}
	q.review.ProposalID, q.review.SourceSnapshot = p.ID, b.SourceSnapshot
	family, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	assertMaterialStatus(t, q.db, family.ID, "current")
	r.Key, r.Result, r.SupersedesAssessmentID = "correct-check", "partial", &first.ID
	if _, err := q.db.AssessOutcome(r); err != nil {
		t.Fatal(err)
	}
	assertMaterialStatus(t, q.db, family.ID, "stale")
}

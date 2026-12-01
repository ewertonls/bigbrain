package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

type applicationFixture struct {
	qualificationFixture
	use                     protocol.ApplicationRecordRequest
	check, utility, summary string
}

func newApplicationFixture(t *testing.T) applicationFixture {
	t.Helper()
	f := applicationFixture{qualificationFixture: newQualificationFixture(t, nil)}
	k, err := f.db.QualifyKnowledge(f.review)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := f.db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: f.review.Scope, Key: "relocated-log", Text: "Copied installation launched successfully", Origin: "tool_result", Source: "Clean trial", ObservedAt: "2026-11-30T14:00:00Z", EvidenceGroupID: "observed-run",
		CheckReceipt: &protocol.CheckReceipt{ExecutionID: "copy-1", CheckDescription: "Launch the copied binary", ArtifactRef: "logs/relocation"}})
	if err != nil {
		t.Fatal(err)
	}
	f.check = ev.ID
	f.utility = candidateEvidenceForTest(t, f.db, "The additional packaging step duplicated the existing check and delayed release", "user_statement")
	f.summary = candidateEvidenceForTest(t, f.db, "It seemed helpful", "agent_summary")
	e := experienceFixture()
	e.Key, e.TaskID = "consumer-episode", "release-candidate"
	consumer, err := f.db.StartExperience(e)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := f.db.RecordAttempt(protocol.AttemptRecordRequest{Key: "consumer-attempt", Scope: e.Scope, ExperienceID: consumer.ID, Approach: "Reuse the clean-installation check", EvidenceIDs: []string{f.check, f.utility, f.summary}})
	if err != nil {
		t.Fatal(err)
	}
	f.use = protocol.ApplicationRecordRequest{Key: "app-exposed", ApplicationID: "saved-use", Scope: e.Scope, ExperienceID: consumer.ID, AttemptID: attempt.ID, KnowledgeID: k.ID, KnowledgeRevision: 1, State: "seen", ContextFingerprint: "consumer-facts", TransitionReason: "Adapter exposed the review", RecordedAt: "2026-11-30T09:00:00-03:00"}
	return f
}

func TestApplicationExactBindingTransitionsAndReplay(t *testing.T) {
	f := newApplicationFixture(t)
	seen, err := f.db.RecordApplication(f.use)
	if err != nil || seen.ID == "" || seen.ID == f.use.ApplicationID || seen.Replayed {
		t.Fatalf("initial: %+v, %v", seen, err)
	}
	apply := f.use
	apply.Key, apply.State, apply.PreviousEventID = "app-applied", "applied", &seen.ID
	apply.Deviation = new("Used the relocated command on the customer host.")
	apply.TransitionReason = "Operator ran the check"
	changed := apply
	changed.Key = "alternative"
	sibling, err := f.db.RecordAttempt(protocol.AttemptRecordRequest{Scope: apply.Scope, Key: "sibling", ExperienceID: apply.ExperienceID, Approach: "Other attempt", EvidenceIDs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	changed.AttemptID = sibling.ID
	_, err = f.db.RecordApplication(changed)
	requireCode(t, err, "INVALID_REQUEST")
	changed = apply
	changed.Key, changed.State = "repeat-exposure", "seen"
	_, err = f.db.RecordApplication(changed)
	requireCode(t, err, "INVALID_REQUEST")
	// An exact observed revision is stable when a later ordinal becomes the
	// head; changing the bound ordinal is a new decision.
	first, err := f.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: apply.Scope, KnowledgeID: apply.KnowledgeID})
	if err != nil {
		t.Fatal(err)
	}
	var approval protocol.QualificationReview
	if err := json.Unmarshal(first.Review, &approval); err != nil {
		t.Fatal(err)
	}
	approval.ID = "next-revision"
	first.Revision.Revision = 2
	reviewPayload, err := protocol.CanonicalLearningJSON(approval)
	if err != nil {
		t.Fatal(err)
	}
	revisionPayload, err := protocol.CanonicalLearningJSON(first.Revision)
	if err != nil {
		t.Fatal(err)
	}
	spikeQuery(t, f.db, `MATCH (h:LearningHead {knowledge_id:$family,scope:$scope})
SET h.revision=2 CREATE (:LearningRevision {id:$id,knowledge_id:$family,scope:$scope,revision:2,lifecycle:'qualified',required_support:2,payload:$revision}),
(:LearningReview {id:$id,scope:$scope,decision:'accept',payload:$review});`, map[string]any{"family": apply.KnowledgeID, "scope": apply.Scope, "id": approval.ID, "revision": string(revisionPayload), "review": string(reviewPayload)})
	spikeQuery(t, f.db, `MATCH (old:LearningRevision {id:$family,scope:$scope})-[:LearningSupport]->(s:Memory {scope:$scope}),
(v:LearningRevision {id:$id,scope:$scope}) CREATE (v)-[:LearningSupport {scope:$scope}]->(s);`, map[string]any{"family": apply.KnowledgeID, "scope": apply.Scope, "id": approval.ID})
	changed = apply
	changed.Key, changed.KnowledgeRevision = "changed-revision", 2
	_, err = f.db.RecordApplication(changed)
	requireCode(t, err, "INVALID_REQUEST")
	applied, err := f.db.RecordApplication(apply)
	if err != nil || applied.Replayed || applied.ID == seen.ID {
		t.Fatalf("new transition: %+v, %v", applied, err)
	}
	other := apply
	other.Key, other.State = "competing", "skipped"
	_, err = f.db.RecordApplication(other)
	requireCode(t, err, "STALE_REVISION")
	other.PreviousEventID = &applied.ID
	_, err = f.db.RecordApplication(other)
	requireCode(t, err, "INVALID_REQUEST")
	requireSpikeRows(t, f.db, "MATCH (a:LearningApplication) RETURN a.scope,a.application_id,a.current_event_id,a.knowledge_revision;", nil, []any{f.use.Scope, f.use.ApplicationID, applied.ID, int64(1)})
	rows := spikeQuery(t, f.db, "MATCH (e:LearningApplicationEvent {id:$id}) RETURN e.payload;", map[string]any{"id": applied.ID})
	var event protocol.ApplicationRecord
	if err := json.Unmarshal([]byte(rows[0][0].(string)), &event); err != nil {
		t.Fatal(err)
	}
	canonical, err := apply.Canonical()
	if err != nil || !reflect.DeepEqual(event, canonical.Record(applied.ID)) {
		t.Fatalf("stored event: %+v, %v", event, err)
	}
	f.db.Close()
	f.db = openTestStoreWithMaxDBSize(t, f.path, raceSafeMaxDBSize)
	for _, tc := range []struct {
		r     protocol.ApplicationRecordRequest
		event string
	}{{f.use, seen.ID}, {apply, applied.ID}} {
		tc.r.RecordedAt = "2026-11-30T12:00:00Z"
		if got, err := f.db.RecordApplication(tc.r); err != nil || got != (protocol.WriteResult{ID: tc.event, Replayed: true}) {
			t.Fatalf("reopened replay: %+v, %v", got, err)
		}
	}
	apply.TransitionReason = "Different intent"
	_, err = f.db.RecordApplication(apply)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	requireSpikeRows(t, f.db, "MATCH (r:Receipt {operation:'application-record-v1'}) RETURN count(*);", nil, []any{int64(2)})
	direct := f.use
	direct.Key, direct.ApplicationID, direct.State, direct.AttemptID = "direct", "other-use", "applied", sibling.ID
	if _, err := f.db.RecordApplication(direct); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationLocalNamespaceAndExactReferences(t *testing.T) {
	f := newApplicationFixture(t)
	a, err := f.db.RecordApplication(f.use)
	if err != nil {
		t.Fatal(err)
	}
	// A second project may choose exactly the same stable application ID.
	// Its own event and its qualified knowledge still have separate identities.
	const b = "project:B"
	grant := `{"policy_version":"assisted-v1","grants":[{"scope":"project:B","reviewer":"operator","reviewer_origin":"authorized_agent","knowledge_kinds":["lesson","warning"]}]}`
	if err := os.WriteFile(filepath.Join(filepath.Dir(f.path), "review-policy.json"), []byte(grant), 0600); err != nil {
		t.Fatal(err)
	}
	source := recordForTest(t, f.db, protocol.RecordRequest{Scope: b, Key: "b-source", Text: "B's observed result", Source: "Run"})
	e := experienceFixture(source.ID)
	e.Scope, e.Key = b, "b-episode"
	ep, err := f.db.StartExperience(e)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := f.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: b, ExperienceID: ep.ID})
	if err != nil {
		t.Fatal(err)
	}
	p := f.proposal
	p.Key, p.Scope, p.ExperienceID, p.SourceSnapshot = "b-candidate", b, ep.ID, bundle.SourceSnapshot
	p.SupportingEvidenceIDs, p.ContraryEvidenceIDs = []string{source.ID}, []string{}
	prop, err := f.db.SubmitLearning(p)
	if err != nil {
		t.Fatal(err)
	}
	review := f.review
	review.Key, review.Scope, review.ProposalID, review.SourceSnapshot = "b-review", b, prop.ID, bundle.SourceSnapshot
	k, err := f.db.QualifyKnowledge(review)
	if err != nil {
		t.Fatal(err)
	}
	att, err := f.db.RecordAttempt(protocol.AttemptRecordRequest{Scope: b, Key: "b-attempt", ExperienceID: ep.ID, Approach: "Use the review", EvidenceIDs: []string{source.ID}})
	if err != nil {
		t.Fatal(err)
	}
	br := f.use
	br.Key, br.Scope, br.AttemptID, br.ExperienceID = "b-seen", b, att.ID, ep.ID
	_, err = f.db.RecordApplication(br)
	requireCode(t, err, "NOT_FOUND")
	br.KnowledgeID = "made-up"
	_, err = f.db.RecordApplication(br)
	requireCode(t, err, "NOT_FOUND")
	br.KnowledgeID, br.KnowledgeRevision = k.ID, 2
	_, err = f.db.RecordApplication(br)
	requireCode(t, err, "NOT_FOUND")
	br.KnowledgeRevision = 1
	be, err := f.db.RecordApplication(br)
	if err != nil || be.ID == a.ID {
		t.Fatalf("scoped same-ID application: %+v, %v", be, err)
	}
	br.Key, br.PreviousEventID, br.State = "b-follow", &a.ID, "applied"
	_, err = f.db.RecordApplication(br)
	requireCode(t, err, "NOT_FOUND")
	br.PreviousEventID = &be.ID
	if _, err := f.db.RecordApplication(br); err != nil {
		t.Fatal(err)
	}
	requireSpikeRows(t, f.db, "MATCH (a:LearningApplication {application_id:$id}) RETURN a.scope,a.knowledge_id ORDER BY a.scope;", map[string]any{"id": br.ApplicationID}, []any{f.use.Scope, f.use.KnowledgeID}, []any{b, k.ID})
}

func TestApplicationOutcomeSeparatesResultAndUsefulness(t *testing.T) {
	f := newApplicationFixture(t)
	seen, err := f.db.RecordApplication(f.use)
	if err != nil {
		t.Fatal(err)
	}
	skipped := f.use
	skipped.Key, skipped.State, skipped.ApplicationID = "skip", "skipped", "alternative-use"
	if _, err := f.db.RecordApplication(skipped); err != nil {
		t.Fatal(err)
	}
	r := protocol.OutcomeAssessRequest{Scope: f.use.Scope, Key: "outcome", TargetKind: "application", TargetID: f.use.ApplicationID, ExecutionID: "copy-1", Result: "success", Utility: "unknown", ObservedAt: "2026-11-30T14:00:00Z", UtilityEvidenceIDs: []string{}, Verification: protocol.Verification{Kind: "deterministic_check", Assessor: "runner", CheckDescription: "Launch the copied binary", EvidenceIDs: []string{f.check}}}
	for _, app := range []string{f.use.ApplicationID, skipped.ApplicationID} {
		x := r
		x.TargetID = app
		_, err := f.db.AssessOutcome(x)
		requireCode(t, err, "INVALID_REQUEST")
		x.Result, x.Utility = "unknown", "helpful"
		x.UtilityAssessor, x.UtilityRationale = new("Observer"), new("The check was useful")
		x.UtilityEvidenceIDs = []string{f.utility}
		_, err = f.db.AssessOutcome(x)
		requireCode(t, err, "INVALID_REQUEST")
	}
	apply := f.use
	apply.Key, apply.State, apply.PreviousEventID = "apply", "applied", &seen.ID
	if _, err := f.db.RecordApplication(apply); err != nil {
		t.Fatal(err)
	}
	x := r
	x.TargetID = seen.ID
	_, err = f.db.AssessOutcome(x)
	requireCode(t, err, "NOT_FOUND")
	got, err := f.db.AssessOutcome(r)
	if err != nil {
		t.Fatal(err)
	}
	if proof, err := f.db.assessmentProof(r.Scope, r.TargetKind, r.TargetID, r.ExecutionID, r.Verification); err != nil || !proof {
		t.Fatalf("application receipt not tied to target execution: %v, %v", proof, err)
	}
	correction := r
	correction.Key, correction.SupersedesAssessmentID = "correction", &got.ID
	correction.Utility = "harmful"
	correction.UtilityAssessor, correction.UtilityRationale = new("Release operator"), new("Duplicated the packaging work even though the binary launched")
	correction.UtilityEvidenceIDs = []string{f.utility}
	foreign := recordForTest(t, f.db, protocol.RecordRequest{Scope: "project:B", Key: "other-proof", Text: "Private source", Source: "Other project"})
	for _, tc := range []struct {
		label, code string
		bad         func(*protocol.OutcomeAssessRequest)
	}{
		{"foreign utility", "NOT_FOUND", func(x *protocol.OutcomeAssessRequest) { x.UtilityEvidenceIDs = []string{foreign.ID} }},
		{"unattached utility", "INVALID_REQUEST", func(x *protocol.OutcomeAssessRequest) { x.UtilityEvidenceIDs = []string{f.utility, f.source} }},
		{"unsupported interpretation", "INVALID_REQUEST", func(x *protocol.OutcomeAssessRequest) { x.UtilityEvidenceIDs = []string{f.summary} }},
		{"unrelated original receipt", "INVALID_REQUEST", func(x *protocol.OutcomeAssessRequest) { x.Verification.EvidenceIDs = []string{f.report} }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			bad := correction
			bad.Key = "reject"
			tc.bad(&bad)
			_, err := f.db.AssessOutcome(bad)
			requireCode(t, err, tc.code)
		})
	}
	updated, err := f.db.AssessOutcome(correction)
	if err != nil {
		t.Fatal(err)
	}
	badExecution := r
	badExecution.Key, badExecution.ExecutionID = "wrong-run", "copy-2"
	_, err = f.db.AssessOutcome(badExecution)
	requireCode(t, err, "INVALID_REQUEST")
	independent := correction
	independent.Key, independent.ExecutionID, independent.Result, independent.Utility = "unknown-task", "incomplete-run", "unknown", "neutral"
	independent.SupersedesAssessmentID = nil
	independent.Verification = protocol.Verification{Kind: "agent_assertion", Assessor: "operator", CheckDescription: "The task result was not observed", EvidenceIDs: []string{}}
	if _, err := f.db.AssessOutcome(independent); err != nil {
		t.Fatalf("known utility despite unknown task result: %v", err)
	}
	requireSpikeRows(t, f.db, "MATCH (o:LearningOutcome {id:$id}) RETURN o.target_id,o.result,o.utility,o.verification_evidence_ids,o.utility_evidence_ids;", map[string]any{"id": updated.ID}, []any{f.use.ApplicationID, "success", "harmful", []any{f.check}, []any{f.utility}})
	f.db.Close()
	f.db = openTestStoreWithMaxDBSize(t, f.path, raceSafeMaxDBSize)
	if replay, err := f.db.AssessOutcome(correction); err != nil || replay != (protocol.WriteResult{ID: updated.ID, Replayed: true}) {
		t.Fatalf("outcome replay: %+v %v", replay, err)
	}
	if supported, err := f.db.applicationUtilitySupported(f.use.Scope, f.use.ApplicationID, []string{f.utility}); err != nil || !supported {
		t.Fatalf("lost observation of utility: %t %v", supported, err)
	}
	if _, err := f.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: r.Scope, ID: f.utility, Key: "retract-utility"}, Reason: "Misattribution", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	if supported, err := f.db.applicationUtilitySupported(f.use.Scope, f.use.ApplicationID, []string{f.utility}); err != nil || supported {
		t.Fatalf("invalid source still proved utility: %t %v", supported, err)
	}
	if proof, err := f.db.assessmentProof(r.Scope, r.TargetKind, r.TargetID, r.ExecutionID, r.Verification); err != nil || !proof {
		t.Fatalf("utility retraction removed independent execution proof: %t %v", proof, err)
	}
}

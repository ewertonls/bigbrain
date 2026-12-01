package store

import (
	"path/filepath"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestAssessmentScopedProofAndCorrections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outcomes.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	const scope = "project:A"
	const check = "Launch the installed package"
	evidence := func(key, owner, origin, execution string) string {
		t.Helper()
		r := protocol.EvidenceRecordRequest{Scope: owner, Key: key, Text: "Observed check", Source: "Test log", Origin: origin, EvidenceGroupID: "same-incident", ObservedAt: "2026-11-01T10:00:00Z"}
		if execution != "" {
			r.CheckReceipt = &protocol.CheckReceipt{ExecutionID: execution, CheckDescription: check, ArtifactRef: "checks/" + execution}
		}
		got, err := db.RecordEvidence(r)
		if err != nil {
			t.Fatal(err)
		}
		return got.ID
	}
	failID := evidence("fail-source", scope, "tool_result", "run-1")
	passID := evidence("pass-source", scope, "tool_result", "run-2")
	userID := evidence("attestation", scope, "user_statement", "")
	foreign := evidence("foreign", "project:B", "tool_result", "run-2")
	noReceipt := evidence("plain-tool", scope, "tool_result", "")
	episode := func(key, owner string, ids ...string) string {
		t.Helper()
		r := experienceFixture(ids...)
		r.Key, r.Scope = key, owner
		got, err := db.StartExperience(r)
		if err != nil {
			t.Fatal(err)
		}
		return got.ID
	}
	exp := episode("episode", scope)
	unrelated := episode("unrelated", scope)
	foreignExp := episode("other-project", "project:B")
	first := protocol.AttemptRecordRequest{Scope: scope, Key: "initial", ExperienceID: exp, Approach: "Copy only executable", EvidenceIDs: []string{failID, noReceipt}}
	initial, err := db.RecordAttempt(first)
	if err != nil {
		t.Fatal(err)
	}
	second := protocol.AttemptRecordRequest{Scope: scope, Key: "retry", ExperienceID: exp, Approach: "Bundle library", EvidenceIDs: []string{passID, userID}, PreviousAttemptID: &initial.ID}
	retry, err := db.RecordAttempt(second)
	if err != nil {
		t.Fatal(err)
	}
	badAttempt := second
	badAttempt.Key = "rejected-attempt"
	badAttempt.ExperienceID = unrelated
	_, err = db.RecordAttempt(badAttempt)
	requireCode(t, err, "NOT_FOUND")
	badAttempt.ExperienceID = foreignExp
	_, err = db.RecordAttempt(badAttempt)
	requireCode(t, err, "NOT_FOUND")
	badAttempt.ExperienceID = exp
	badAttempt.EvidenceIDs = []string{foreign}
	_, err = db.RecordAttempt(badAttempt)
	requireCode(t, err, "NOT_FOUND")

	failed := protocol.OutcomeAssessRequest{
		Scope: scope, Key: "failed", TargetKind: "attempt", TargetID: initial.ID, ExecutionID: "run-1", Result: "failure",
		Verification: protocol.Verification{Kind: "deterministic_check", Assessor: "Runner", CheckDescription: check, EvidenceIDs: []string{failID}},
		ObservedAt:   "2026-11-01T10:02:00Z", Utility: "unknown", UtilityEvidenceIDs: []string{},
	}
	firstResult, err := db.AssessOutcome(failed)
	if err != nil {
		t.Fatal(err)
	}
	passed := failed
	passed.Key, passed.TargetID, passed.ExecutionID, passed.Result = "passed", retry.ID, "run-2", "success"
	passed.Verification.EvidenceIDs = []string{passID}
	lastResult, err := db.AssessOutcome(passed)
	if err != nil {
		t.Fatal(err)
	}
	episodeResult := passed
	episodeResult.TargetKind, episodeResult.TargetID, episodeResult.Key = "experience", exp, "episode-pass"
	if _, err := db.AssessOutcome(episodeResult); err != nil {
		t.Fatalf("episode includes attempt receipt: %v", err)
	}
	episodeFailure := failed
	episodeFailure.TargetKind, episodeFailure.TargetID, episodeFailure.Key = "experience", exp, "episode-fail"
	if _, err := db.AssessOutcome(episodeFailure); err != nil {
		t.Fatalf("a distinct execution should coexist on the same target: %v", err)
	}

	correction := failed
	correction.Key, correction.Result, correction.SupersedesAssessmentID = "correction", "partial", &firstResult.ID
	corrected, err := db.AssessOutcome(correction)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, code string
		alter      func(*protocol.OutcomeAssessRequest)
	}{
		{"superseded predecessor", "STALE_REVISION", func(r *protocol.OutcomeAssessRequest) { r.SupersedesAssessmentID = &firstResult.ID }},
		{"existing execution without predecessor", "STALE_REVISION", func(r *protocol.OutcomeAssessRequest) { r.SupersedesAssessmentID = nil }},
		{"different execution corrected", "STALE_REVISION", func(r *protocol.OutcomeAssessRequest) { r.ExecutionID = "run-9" }},
		{"different target corrected", "STALE_REVISION", func(r *protocol.OutcomeAssessRequest) { r.TargetID = retry.ID }},
		{"foreign target", "NOT_FOUND", func(r *protocol.OutcomeAssessRequest) { r.TargetKind = "experience"; r.TargetID = foreignExp }},
		{"absent predecessor", "NOT_FOUND", func(r *protocol.OutcomeAssessRequest) { r.SupersedesAssessmentID = new("unknown-assessment") }},
		{"wrong execution receipt", "INVALID_REQUEST", func(r *protocol.OutcomeAssessRequest) { r.Verification.EvidenceIDs = []string{passID} }},
		{"wrong check coverage", "INVALID_REQUEST", func(r *protocol.OutcomeAssessRequest) { r.Verification.CheckDescription = "Format Go files" }},
		{"missing runner receipt", "INVALID_REQUEST", func(r *protocol.OutcomeAssessRequest) { r.Verification.EvidenceIDs = []string{noReceipt} }},
		{"foreign proof", "NOT_FOUND", func(r *protocol.OutcomeAssessRequest) { r.Verification.EvidenceIDs = []string{foreign} }},
		{"separate utility refs scoped", "NOT_FOUND", func(r *protocol.OutcomeAssessRequest) { r.UtilityEvidenceIDs = []string{foreign} }},
		{"tool result as user attestation", "INVALID_REQUEST", func(r *protocol.OutcomeAssessRequest) { r.Verification.Kind = "user_attestation" }},
		{"sibling receipt for same execution", "INVALID_REQUEST", func(r *protocol.OutcomeAssessRequest) { r.TargetID = retry.ID; r.SupersedesAssessmentID = nil }},
		{"unrelated episode borrows proof", "INVALID_REQUEST", func(r *protocol.OutcomeAssessRequest) {
			r.TargetKind = "experience"
			r.TargetID = unrelated
			r.SupersedesAssessmentID = nil
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := correction
			bad.SupersedesAssessmentID = &corrected.ID
			bad.Key = "rejected-outcome"
			test.alter(&bad)
			_, err := db.AssessOutcome(bad)
			requireCode(t, err, test.code)
		})
	}
	requireSpikeRows(t, db, "MATCH (r:Receipt) WHERE r.key IN ['rejected-attempt','rejected-outcome'] RETURN r.key;", nil)
	attestation := passed
	attestation.Key, attestation.ExecutionID, attestation.Verification.Kind = "attested", "operator-review", "user_attestation"
	attestation.Verification.EvidenceIDs = []string{userID}
	if _, err := db.AssessOutcome(attestation); err != nil {
		t.Fatal(err)
	}
	assertion := passed
	assertion.Key, assertion.ExecutionID, assertion.Verification.Kind = "asserted", "unverified", "agent_assertion"
	assertion.Verification.EvidenceIDs = []string{}
	if _, err := db.AssessOutcome(assertion); err != nil {
		t.Fatal(err)
	}
	if ok, err := db.assessmentProof(scope, "attempt", retry.ID, assertion.ExecutionID, assertion.Verification); err != nil || ok {
		t.Fatalf("agent assertion counted as proof: %v, %v", ok, err)
	}

	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	if got, err := db.RecordAttempt(second); err != nil || got != (protocol.WriteResult{ID: retry.ID, Replayed: true}) {
		t.Fatalf("attempt retry: %+v, %v", got, err)
	}
	for _, write := range []struct {
		request protocol.OutcomeAssessRequest
		id      string
	}{{failed, firstResult.ID}, {passed, lastResult.ID}, {correction, corrected.ID}} {
		got, err := db.AssessOutcome(write.request)
		if err != nil || got != (protocol.WriteResult{ID: write.id, Replayed: true}) {
			t.Fatalf("assessment retry: %+v, %v", got, err)
		}
	}
	requireSpikeRows(t, db, `MATCH (o:LearningOutcome {scope:$scope,target_id:$target,execution_id:'run-1'})
RETURN o.result,o.supersedes_assessment_id ORDER BY o.result;`, map[string]any{"scope": scope, "target": initial.ID}, []any{"failure", nil}, []any{"partial", firstResult.ID})
	requireSpikeRows(t, db, "MATCH (o:LearningOutcome {id:$id}) RETURN o.result,o.execution_id;", map[string]any{"id": lastResult.ID}, []any{"success", "run-2"})
	requireSpikeRows(t, db, "MATCH (o:LearningOutcome {scope:$scope,target_kind:'experience',target_id:$id}) RETURN o.execution_id,o.result,o.supersedes_assessment_id ORDER BY o.execution_id;",
		map[string]any{"scope": scope, "id": exp}, []any{"run-1", "failure", nil}, []any{"run-2", "success", nil})
}

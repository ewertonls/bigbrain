package store

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestTransferResultsScopeEvidenceAndCorrections(t *testing.T) {
	f := newApplicationFixture(t)
	const family = "public-package"
	putAdviceFixture(t, f.db, "global", family, "Check the installed package", f.proposal.AppliesWhen, "")
	summary := func(scope string, ordinal int64, want protocol.TransferResults) {
		t.Helper()
		want.Scope = scope
		got, err := f.db.transferResults(scope, family, ordinal)
		if err != nil || got == nil || *got != want {
			t.Fatalf("%s revision %d: %+v, want %+v, error %v", scope, ordinal, got, want, err)
		}
	}
	empty := protocol.TransferResults{State: "untested"}
	summary(f.use.Scope, 1, empty)
	if _, err := f.db.transferResults("global", family, 1); err == nil {
		t.Fatal("accepted unscoped target results")
	}
	use := f.use
	use.KnowledgeID, use.KnowledgeScope = family, "global"
	record := func(r protocol.ApplicationRecordRequest) string {
		t.Helper()
		w, err := f.db.RecordApplication(r)
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
	seen := record(use)
	skip := use
	skip.Key, skip.State, skip.PreviousEventID = "skip-transfer", "skipped", &seen
	record(skip)
	summary(use.Scope, 1, empty)
	use.ApplicationID, use.Key, use.State = "trial-one", "first-transfer", "applied"
	record(use)
	summary(use.Scope, 1, protocol.TransferResults{State: "untested", Applications: 1, Episodes: 1})
	summary(use.Scope, 2, empty)
	local := f.use
	local.Key, local.State, local.ApplicationID = "local-apply", "applied", "use-local"
	record(local)
	second := use
	second.Key, second.ApplicationID = "second-transfer", "trial-two"
	record(second)
	// A second app in the same episode can contribute evidence, but does
	// not turn one successful task into two independently successful tasks.
	outcome := protocol.OutcomeAssessRequest{Key: "success-1", Scope: use.Scope, TargetKind: "application", TargetID: use.ApplicationID,
		ExecutionID: "copy-1", Result: "success", ObservedAt: use.RecordedAt, Utility: "harmful",
		UtilityAssessor: new("operator"), UtilityRationale: new("The extra step delayed release."), UtilityEvidenceIDs: []string{f.utility},
		Verification: protocol.Verification{Kind: "deterministic_check", Assessor: "local runner", CheckDescription: "Launch the copied binary", EvidenceIDs: []string{f.check}}}
	assess := func(r protocol.OutcomeAssessRequest) string {
		t.Helper()
		w, err := f.db.AssessOutcome(r)
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
	prior := assess(outcome)
	two := outcome
	two.Key, two.TargetID = "success-2", second.ApplicationID
	secondPrior := assess(two)
	counts := protocol.TransferResults{State: "observed", Applications: 2, Episodes: 1, VerifiedSuccess: 1, Harmful: 1}
	summary(use.Scope, 1, counts)
	summary("project:B", 1, empty)
	// One corrected target does not discard another app's live result. A
	// single episode can appear in two categories following different trials.
	fix := outcome
	fix.Key, fix.SupersedesAssessmentID, fix.Result, fix.Utility = "correct-1", &prior, "failure", "helpful"
	assess(fix)
	counts.VerifiedFailure, counts.Helpful = 1, 1
	summary(use.Scope, 1, counts)
	two.Key, two.SupersedesAssessmentID, two.Result, two.Utility = "correct-2", &secondPrior, "partial", "neutral"
	assess(two)
	counts.VerifiedSuccess, counts.Harmful, counts.VerifiedPartial, counts.Neutral = 0, 0, 1, 1
	summary(use.Scope, 1, counts)
	params := map[string]any{"id": f.check}
	receipt := spikeQuery(t, f.db, "MATCH (m:Memory {id:$id}) RETURN m.check_receipt;", params)[0][0]
	spikeQuery(t, f.db, "MATCH (m:Memory {id:$id}) SET m.check_receipt='{';", params)
	damaged := counts
	damaged.VerifiedFailure, damaged.VerifiedPartial = 0, 0
	summary(use.Scope, 1, damaged)
	request := adviceRequest("installed package")
	request.IncludeGlobal = true
	packet, err := f.db.TaskAdvice(request)
	if err != nil || len(packet.Items) == 0 {
		t.Fatalf("damaged receipt interrupted advice: %+v, %v", packet, err)
	}
	spikeQuery(t, f.db, "MATCH (m:Memory {id:$id}) SET m.check_receipt=$receipt;", map[string]any{"id": f.check, "receipt": receipt})
	// Unsupported agent success does not supply a task result when the
	// independent utility observations or runner receipts are retracted.
	if _, err := f.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: use.Scope, Key: "invalidate-utility", ID: f.utility}, Reason: "Incorrect attribution", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	counts.Neutral, counts.Helpful = 0, 0
	summary(use.Scope, 1, counts)
	if _, err := f.db.Delete(protocol.MemoryWriteRequest{Scope: use.Scope, Key: "erase-receipt", ID: f.check}); err != nil {
		t.Fatal(err)
	}
	agent := outcome
	agent.Key, agent.ExecutionID, agent.Utility = "agent-only", "reported", "unknown"
	agent.Verification = protocol.Verification{Kind: "agent_assertion", Assessor: "agent", CheckDescription: "Reported success", EvidenceIDs: []string{}}
	agent.UtilityEvidenceIDs, agent.UtilityAssessor, agent.UtilityRationale = []string{}, nil, nil
	assess(agent)
	counts.VerifiedPartial, counts.VerifiedFailure, counts.State = 0, 0, "untested"
	summary(use.Scope, 1, counts)
	f.db.Close()
	f.db = openTestStoreWithMaxDBSize(t, f.path, raceSafeMaxDBSize)
	summary(use.Scope, 1, counts)
	summary("project:B", 1, empty)
	// A restored stable row cannot attribute a private event to a public
	// family when the original event still identifies the local revision.
	spikeQuery(t, f.db, `MATCH (a:LearningApplication {scope:$scope,application_id:$id})
SET a.knowledge_scope='global',a.knowledge_id=$family;`, map[string]any{"scope": local.Scope, "family": family, "id": local.ApplicationID})
	counts.State = "incomplete"
	summary(use.Scope, 1, counts)
}

func TestTransferResultsRequireCompleteVerification(t *testing.T) {
	f := newApplicationFixture(t)
	putAdviceFixture(t, f.db, "global", "public", "Check the target", f.proposal.AppliesWhen, "")
	use := f.use
	use.KnowledgeID, use.KnowledgeScope, use.State = "public", "global", "applied"
	if _, err := f.db.RecordApplication(use); err != nil {
		t.Fatal(err)
	}
	// Both receipts match the exact check and execution. A remaining
	// receipt cannot vouch for an entire verification after erasure.
	extra, err := f.db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: use.Scope, Key: "repeat-check", Text: "Second part of the check",
		Source: "Runner", Origin: "tool_result", EvidenceGroupID: use.AttemptID, ObservedAt: use.RecordedAt,
		CheckReceipt: &protocol.CheckReceipt{ExecutionID: "copy-1", CheckDescription: "Launch the copied binary", ArtifactRef: "second-log"}})
	if err != nil {
		t.Fatal(err)
	}
	r := protocol.OutcomeAssessRequest{Scope: use.Scope, Key: "verification", TargetKind: "application", TargetID: use.ApplicationID, ExecutionID: "copy-1",
		Result: "success", ObservedAt: use.RecordedAt, Verification: protocol.Verification{Kind: "deterministic_check", Assessor: "runner",
			CheckDescription: "Launch the copied binary", EvidenceIDs: []string{f.check, extra.ID}}, Utility: "helpful", UtilityAssessor: new("operator"),
		UtilityRationale: new("The packaging report located the missing file."), UtilityEvidenceIDs: []string{f.utility}}
	if _, err := f.db.AssessOutcome(r); err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		result, err := f.db.transferResults(use.Scope, use.KnowledgeID, 1)
		if err != nil || result.VerifiedSuccess != want || result.Helpful != 1 || result.State != "observed" {
			t.Fatalf("separate dimensions: %+v, %v", result, err)
		}
		history, err := f.db.ReadExperience(protocol.ExperienceReadRequest{Scope: use.Scope, ID: use.ExperienceID})
		if err != nil || len(history.Assessments) != 1 {
			t.Fatalf("experience history: %+v, %v", history, err)
		}
		var recorded protocol.OutcomeReadRecord
		if err := json.Unmarshal(history.Assessments[0], &recorded); err != nil || recorded.IndependentlyVerified != (want == 1) || recorded.EffectiveUtility != "helpful" {
			t.Fatalf("history disagrees on current proof: %+v, %v", recorded, err)
		}
	}
	check(1)
	// A malformed retained receipt cannot hide another genuine matching
	// one. Swap which row is damaged to cover either possible read order.
	for _, id := range []string{f.check, extra.ID} {
		params := map[string]any{"id": id}
		raw := spikeQuery(t, f.db, "MATCH (m:Memory {id:$id}) RETURN m.check_receipt;", params)[0][0]
		spikeQuery(t, f.db, "MATCH (m:Memory {id:$id}) SET m.check_receipt='{';", params)
		check(1)
		spikeQuery(t, f.db, "MATCH (m:Memory {id:$id}) SET m.check_receipt=$raw;", map[string]any{"id": id, "raw": raw})
	}
	if _, err := f.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: use.Scope, Key: "reject-one", ID: extra.ID}, Reason: "Wrong artifact", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	check(0)
	if _, err := f.db.Delete(protocol.MemoryWriteRequest{Scope: use.Scope, Key: "erase-one", ID: extra.ID}); err != nil {
		t.Fatal(err)
	}
	check(0)
}

func TestTransferCountsObservedEpisodesWithinTarget(t *testing.T) {
	f := newApplicationFixture(t)
	putAdviceFixture(t, f.db, "global", "public", "Check the target", f.proposal.AppliesWhen, "")
	for i, trial := range []struct{ scope, app, utility string }{
		{"project:A", "shared-id", "helpful"}, {"project:A", "another-use", "helpful"}, {"project:B", "shared-id", "harmful"},
	} {
		tag := fmt.Sprint(i)
		proof, err := f.db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: trial.scope, Key: "transfer-report-" + tag, Text: "User reported the effect on this task.", Source: "Operator", Origin: "user_statement", EvidenceGroupID: tag, ObservedAt: f.use.RecordedAt})
		if err != nil {
			t.Fatal(err)
		}
		ep := experienceFixture()
		ep.Scope, ep.Key, ep.TaskID = trial.scope, "transfer-experience-"+tag, "task-"+tag
		start, err := f.db.StartExperience(ep)
		if err != nil {
			t.Fatal(err)
		}
		attempt, err := f.db.RecordAttempt(protocol.AttemptRecordRequest{Scope: trial.scope, Key: "transfer-attempt-" + tag, ExperienceID: start.ID, Approach: "Use public revision 1", EvidenceIDs: []string{proof.ID}})
		if err != nil {
			t.Fatal(err)
		}
		app := f.use
		app.Key, app.ApplicationID, app.Scope, app.State = "transfer-application-"+tag, trial.app, trial.scope, "applied"
		app.ExperienceID, app.AttemptID, app.KnowledgeScope, app.KnowledgeID = start.ID, attempt.ID, "global", "public"
		if _, err := f.db.RecordApplication(app); err != nil {
			t.Fatal(err)
		}
		_, err = f.db.AssessOutcome(protocol.OutcomeAssessRequest{Scope: trial.scope, Key: "transfer-outcome-" + tag, TargetKind: "application", TargetID: trial.app, ExecutionID: "run",
			Result: "unknown", Verification: protocol.Verification{Kind: "agent_assertion", Assessor: "Agent", CheckDescription: "No independent task check.", EvidenceIDs: []string{}},
			ObservedAt: app.RecordedAt, Utility: trial.utility, UtilityAssessor: new("Operator"), UtilityRationale: new("The effect was observed."), UtilityEvidenceIDs: []string{proof.ID}})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []protocol.TransferResults{
		{Scope: "project:A", State: "observed", Applications: 2, Episodes: 2, Helpful: 2},
		{Scope: "project:B", State: "observed", Applications: 1, Episodes: 1, Harmful: 1},
	} {
		got, err := f.db.transferResults(want.Scope, "public", 1)
		if err != nil || *got != want {
			t.Fatalf("scope %s: %+v, want %+v, %v", want.Scope, got, want, err)
		}
	}
}

func TestTransferLimitsOnlyInspectEffectiveTargetRows(t *testing.T) {
	f := newApplicationFixture(t)
	putAdviceFixture(t, f.db, "global", "public", "Check the target", f.proposal.AppliesWhen, "")
	use := f.use
	use.KnowledgeScope, use.KnowledgeID, use.State = "global", "public", "applied"
	if _, err := f.db.RecordApplication(use); err != nil {
		t.Fatal(err)
	}
	check := func(state string, applications int) {
		t.Helper()
		got, err := f.db.transferResults(use.Scope, use.KnowledgeID, 1)
		if err != nil || got.State != state || got.Applications != applications || got.Episodes != 1 {
			t.Fatalf("budget: %+v, %v", got, err)
		}
	}
	r := protocol.OutcomeAssessRequest{Scope: use.Scope, TargetKind: "application", TargetID: use.ApplicationID, Result: "unknown", Utility: "unknown", UtilityEvidenceIDs: []string{}, ObservedAt: use.RecordedAt,
		Verification: protocol.Verification{Kind: "agent_assertion", Assessor: "agent", CheckDescription: "No test ran", EvidenceIDs: []string{}}}
	for i := range transferInspectionLimit + 1 {
		r.Key, r.ExecutionID = fmt.Sprintf("trial-%d", i), fmt.Sprint(i)
		if _, err := f.db.AssessOutcome(r); err != nil {
			t.Fatal(err)
		}
		if i+1 == transferInspectionLimit {
			check("untested", 1)
		}
	}
	check("incomplete", 1)
	for i := range transferInspectionLimit {
		use.Key, use.ApplicationID = fmt.Sprintf("use-%d", i), fmt.Sprint(i)
		if _, err := f.db.RecordApplication(use); err != nil {
			t.Fatal(err)
		}
	}
	check("incomplete", transferInspectionLimit)
	foreign, err := f.db.transferResults("project:B", use.KnowledgeID, 1)
	if err != nil || *foreign != (protocol.TransferResults{Scope: "project:B", State: "untested"}) {
		t.Fatalf("hidden rows consumed B's inspection limit: %+v, %v", foreign, err)
	}
}

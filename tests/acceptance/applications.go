package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func verifyApplications(c cli, faultBinary, family string) {
	const scope, at = "project:A", "2026-10-03T10:00:00Z"
	pin := status(c).DatabaseID
	command := func(group, action, name string, body any) []string {
		file := saveLearningRequest(c.db+"-use-"+name+".json", body)
		return []string{group, action, "--project", "A", "--database-id", pin, "--request", file}
	}
	session := "release-session-B"
	target := protocol.ExperienceStartRequest{
		Scope: scope, Key: "target-episode", TaskID: "target-package", Goal: "Check another relocated package",
		Context: protocol.TaskContext{"target.os": "linux"}, ContextOrigins: map[string]protocol.ContextOrigin{
			"target.os": {Origin: "user_statement", Source: "Requested target"},
		}, HostSessionID: &session, Producer: protocol.Producer{Agent: "acceptance", Source: "Target fixture", PromptVersion: "1"},
		StartedAt: at, EvidenceIDs: []string{},
	}
	episode := write(c, command("experience", "start", "target", target)...).ID
	attempt := write(c, command("experience", "attempt", "try", protocol.AttemptRecordRequest{Scope: scope,
		Key: "target-attempt", ExperienceID: episode, Approach: "Run the existing smoke check plus the suggested resource read",
		EvidenceIDs: []string{}})...).ID
	r := protocol.ApplicationRecordRequest{Scope: scope, Key: "target-seen", ExperienceID: episode, AttemptID: attempt,
		ApplicationID: "decision-package", KnowledgeID: family, KnowledgeRevision: 1, State: "seen",
		ContextFingerprint: "release-session-B-target-linux", RecordedAt: at, TransitionReason: "CLI delivered the reviewed check"}
	seenArgs := command("application", "record", "seen", r)
	seen := write(c, seenArgs...).ID

	r.Key, r.PreviousEventID, r.State, r.TransitionReason = "target-applied", &seen, "applied", "Added the reviewed read to the package plan"
	appliedArgs := command("application", "record", "applied", r)
	shutdown(c)
	owner, _, pending := pausedWrite(c, faultBinary, "after", appliedArgs)
	interrupt(owner, pending)
	applied := write(c, appliedArgs...)
	require(applied.Replayed && applied.ID != seen, "lost applied response did not restore the committed event")
	require(write(c, seenArgs...).ID == seen && write(c, appliedArgs...).ID == applied.ID, "replayed events changed identity")
	changed := r
	changed.TransitionReason = "Different saved intent"
	expectError(c.run(command("application", "record", "changed", changed)...), "IDEMPOTENCY_CONFLICT")
	checkRun := checkPackagedResource(c, "target-run", at, true)
	checkRun.EvidenceGroupID = attempt
	proof := write(c, command("evidence", "record", "run", checkRun)...).ID
	// The fixture already performs one read in its package smoke check. Applying
	// the extra check incurs a second full read of the same installed file.
	resource := filepath.Join(c.db+"-relocated-target-run", "resource")
	repeated, err := os.ReadFile(resource)
	check(err)
	require(string(repeated) == checkRun.Text, "second package check read different content")
	artifact := c.db + "-extra-read.log"
	check(os.WriteFile(artifact, repeated, 0600))
	extra := protocol.EvidenceRecordRequest{Scope: scope, Key: "redundant-check", Origin: "tool_result",
		Text: "The additional check reread the same installed bytes as the smoke check.", Source: artifact,
		EvidenceGroupID: attempt, ObservedAt: at}
	cost := write(c, command("evidence", "record", "extra", extra)...).ID
	outcome := protocol.OutcomeAssessRequest{Scope: scope, Key: "target-outcome", TargetKind: "application",
		TargetID: r.ApplicationID, ExecutionID: "target-run", Result: "success", Utility: "unknown", UtilityEvidenceIDs: []string{},
		ObservedAt: at, Verification: protocol.Verification{Kind: "deterministic_check", Assessor: "runner",
			CheckDescription: packagingCheck, EvidenceIDs: []string{proof}}}
	utility := outcome
	utility.Utility, utility.UtilityAssessor, utility.UtilityRationale = "harmful", new("operator"), new("The suggested check duplicated a full read.")
	utility.UtilityEvidenceIDs = []string{cost}
	first := write(c, command("application", "outcome", "result", outcome)...).ID
	utility.Key, utility.SupersedesAssessmentID = "record-cost", &first
	last := write(c, command("application", "outcome", "cost", utility)...).ID
	shutdown(c)
	decision := decode[protocol.ApplicationReadResult](c.run("application", "read", "--project", "A", "--id", r.ApplicationID))
	require(len(decision.Events) == 2 && decision.Events[0].ID == seen && decision.Events[1].ID == applied.ID && decision.Events[1].Current, "stable ID read lost the decision")
	event := decode[protocol.ApplicationReadResult](c.run("application", "read", "--project", "A", "--event", seen))
	require(len(event.Events) == 1 && event.Events[0].ID == seen && !event.Events[0].Current, "event ID read lost the original exposure")
	expectError(c.run("application", "read", "--project", "B", "--event", seen), "NOT_FOUND")
	packet := decode[protocol.ExperienceReadResult](c.run("experience", "read", "--project", "A", "--id", episode))
	count := 0
	for _, raw := range packet.Applications {
		var ev protocol.ApplicationReadRecord
		check(json.Unmarshal(raw, &ev))
		require(ev.KnowledgeID == family && ev.KnowledgeRevision == 1 && ev.ApplicationID == r.ApplicationID, "changed revision or identity")
		if ev.Current && ev.State == "applied" {
			count++
		}
	}
	require(!packet.Truncated && len(packet.Applications) == 2 && count == 1 && len(packet.Assessments) == 2, "incorrect application or result count")
	for _, raw := range packet.Assessments {
		var ev protocol.OutcomeReadRecord
		check(json.Unmarshal(raw, &ev))
		require(ev.TargetID == r.ApplicationID && ev.Result == "success", "lost the successful task outcome")
		require(ev.ID == first && !ev.Effective && ev.EffectiveUtility == "unknown" ||
			ev.ID == last && ev.Effective && ev.IndependentlyVerified && ev.EffectiveUtility == "harmful", "incorrect utility attribution: %+v", ev)
	}
	r.ApplicationID, r.Key, r.PreviousEventID, r.State = "competing-decision", "race-seen", nil, "seen"
	head := write(c, command("application", "record", "race-seen", r)...).ID
	utility.Key, utility.TargetID, utility.SupersedesAssessmentID = "unapplied-cost", r.ApplicationID, nil
	expectError(c.run(command("application", "outcome", "not-applied", utility)...), "INVALID_REQUEST")
	r.PreviousEventID = &head
	results := make(chan invocation, 2)
	for _, decision := range []string{"applied", "skipped"} {
		r.Key, r.State, r.TransitionReason = "race-"+decision, decision, "Concurrent target decision: "+decision
		args := command("application", "record", r.Key, r)
		go func() { results <- c.run(args...) }()
	}
	winners := 0
	for range 2 {
		call := <-results
		check(call.err)
		if call.envelope.Error == nil {
			require(!decode[writeResult](call).Replayed, "unexpected replay in two-client race")
			winners++
		} else {
			expectError(call, "STALE_REVISION")
		}
	}
	require(winners == 1, "expected one winning CLI transition, got %d", winners)
}

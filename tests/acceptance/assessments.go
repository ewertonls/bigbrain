package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const packagingCheck = "Read the resource from the relocated package"

func checkPackagedResource(c cli, execution, observedAt string, includeResource bool) protocol.EvidenceRecordRequest {
	staging := c.db + "-stage-" + execution
	relocated := c.db + "-relocated-" + execution
	check(os.Mkdir(staging, 0700))
	const contents = "package resource"
	if includeResource {
		check(os.WriteFile(filepath.Join(staging, "resource"), []byte(contents), 0600))
	}
	check(os.Rename(staging, relocated))
	data, err := os.ReadFile(filepath.Join(relocated, "resource"))
	observation := string(data)
	if includeResource {
		check(err)
		require(observation == contents, "relocated resource changed")
	} else {
		require(errors.Is(err, os.ErrNotExist), "expected the missing packaged resource: %v", err)
		observation = err.Error()
	}
	artifact := c.db + "-check-" + execution + ".log"
	check(os.WriteFile(artifact, []byte(observation), 0600))
	return protocol.EvidenceRecordRequest{
		Scope: "project:A", Key: "check-" + execution, Text: observation, Source: artifact,
		Origin: "tool_result", EvidenceGroupID: "packaging-01", ObservedAt: observedAt,
		CheckReceipt: &protocol.CheckReceipt{ExecutionID: execution, CheckDescription: packagingCheck, ArtifactRef: artifact},
	}
}

// Use separate CLI invocations and keep each saved input available after loss
// of an acknowledgement. The check's execution ID is distinct from the episode.
func verifyExecutionAssessments(c cli, faultBinary, episodeID, failureSource string) {
	const scope = "project:A"
	pin := status(c).DatabaseID
	command := func(group, action, filename string, body any) []string {
		path := saveLearningRequest(c.db+"-"+filename+".json", body)
		return []string{group, action, "--project", "A", "--request", path, "--database-id", pin}
	}
	first := protocol.AttemptRecordRequest{
		Scope: scope, Key: "try1", ExperienceID: episodeID,
		Approach: "Copy the binary", EvidenceIDs: []string{failureSource},
	}
	attempt := write(c, command("experience", "attempt", "try1", first)...).ID
	report := protocol.OutcomeAssessRequest{
		Scope: scope, Key: "fail", TargetKind: "attempt", TargetID: attempt, ExecutionID: "first", Result: "failure",
		Verification: protocol.Verification{Kind: "deterministic_check", Assessor: "runner", CheckDescription: packagingCheck, EvidenceIDs: []string{failureSource}},
		ObservedAt:   "2026-10-01T12:02:00Z", Utility: "unknown", UtilityEvidenceIDs: []string{},
	}
	initial := write(c, command("experience", "outcome", "fail", report)...).ID
	successCheck := checkPackagedResource(c, "second", "2026-10-01T12:05:00Z", true)
	passID := write(c, command("evidence", "record", "pass-check", successCheck)...).ID
	next := protocol.AttemptRecordRequest{Scope: scope, Key: "try2", ExperienceID: episodeID, PreviousAttemptID: &attempt, Approach: "Include the package resource", EvidenceIDs: []string{passID}}
	second := write(c, command("experience", "attempt", "try2", next)...).ID
	pass := report
	pass.Key, pass.TargetID, pass.ExecutionID, pass.Result, pass.ObservedAt = "pass", second, "second", "success", successCheck.ObservedAt
	pass.Verification.EvidenceIDs = []string{passID}
	passArgs := command("experience", "outcome", "pass", pass)
	shutdown(c)
	owner, _, pending := pausedWrite(c, faultBinary, "after", passArgs)
	interrupt(owner, pending)
	resumed := write(c, passArgs...)
	require(resumed.Replayed, "retry duplicated a successful assessment")
	changed := pass
	changed.Result = "unknown"
	expectError(c.run(command("experience", "outcome", "changed-pass", changed)...), "IDEMPOTENCY_CONFLICT")
	modifiedAttempt := next
	modifiedAttempt.Approach = "Different action under the same key"
	expectError(c.run(command("experience", "attempt", "changed-attempt", modifiedAttempt)...), "IDEMPOTENCY_CONFLICT")
	correction := report
	correction.Key, correction.SupersedesAssessmentID, correction.Result = "correct", &initial, "partial"
	correction.ObservedAt = "2026-10-01T12:06:00Z"
	corrected := write(c, command("experience", "outcome", "correct", correction)...).ID
	correction.Key = "competing"
	expectError(c.run(command("experience", "outcome", "competing", correction)...), "STALE_REVISION")
	asserted := protocol.OutcomeAssessRequest{
		Scope: scope, Key: "reported", TargetKind: "experience", TargetID: episodeID, ExecutionID: "overall", Result: "success",
		Verification: protocol.Verification{Kind: "agent_assertion", Assessor: "adapter", CheckDescription: "Agent reports task complete", EvidenceIDs: []string{}},
		ObservedAt:   correction.ObservedAt, Utility: "unknown", UtilityEvidenceIDs: []string{},
	}
	assertedID := write(c, command("experience", "outcome", "reported", asserted)...).ID
	shutdown(c)
	packet := decode[protocol.ExperienceReadResult](c.run("experience", "read", "--project", "A", "--id", episodeID))
	require(!packet.Truncated && len(packet.Attempts) == 2 && len(packet.Assessments) == 4, "lost or duplicated execution history")
	observed := map[string]protocol.OutcomeReadRecord{}
	verifiedSuccess := 0
	for _, raw := range packet.Assessments {
		var row protocol.OutcomeReadRecord
		check(json.Unmarshal(raw, &row))
		observed[row.ID] = row
		if row.Effective && row.IndependentlyVerified && row.Result == "success" {
			verifiedSuccess++
		}
	}
	require(!observed[initial].Effective && observed[initial].Result == "failure" && observed[corrected].Effective && observed[corrected].ExecutionID == "first", "discarded original assessment or miscounted correction")
	require(observed[resumed.ID].Effective && observed[resumed.ID].ExecutionID == "second" && observed[assertedID].Effective && !observed[assertedID].IndependentlyVerified && verifiedSuccess == 1, "incorrect verified success count")
}

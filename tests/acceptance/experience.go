package main

import (
	"encoding/json"
	"os"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

var experienceChecks = []string{
	"experience_capture_and_replay", "attempts_and_corrections",
	"scoped_synthesis_bundle", "candidate_submission_and_replay",
	"assisted_qualification_and_support", "revision_application_and_utility", "qualified_task_advice",
	"qualification_crash_recovery", "scoped_learning_deletion",
}

func saveLearningRequest(path string, request any) string {
	payload, err := json.Marshal(request)
	check(err)
	check(os.WriteFile(path, payload, 0600))
	return path
}

func verifyExperienceCapture(c cli, faultBinary string) {
	defer func() { c.run("shutdown") }()
	evidence := checkPackagedResource(c, "first", "2026-10-01T12:00:00Z", false)
	ev := write(c, "evidence", "record", "--project", "A", "--request", saveLearningRequest(c.db+"-evidence.json", evidence))
	foreign := write(c, recordArgs("private-b", "Other project", "Project B", "--project", "B")...)
	session := "session-A"
	request := protocol.ExperienceStartRequest{
		Scope: "project:A", Key: "episode-1", TaskID: "package-relocation", Goal: "Package a relocatable command",
		Context: protocol.TaskContext{"target.os": "linux", "native_library.available": false},
		ContextOrigins: map[string]protocol.ContextOrigin{
			"target.os":                {Origin: "user_statement", Source: "Requested target"},
			"native_library.available": {Origin: "tool_result", Source: "Clean environment check"},
		},
		Producer:  protocol.Producer{Agent: "acceptance", PromptVersion: "1", Source: "Fixture runner"},
		StartedAt: "2026-10-01T12:01:00Z", EvidenceIDs: []string{ev.ID}, HostSessionID: &session,
	}
	args := []string{"experience", "start", "--project", "A", "--request", saveLearningRequest(c.db+"-start.json", request), "--database-id", status(c).DatabaseID}
	shutdown(c)
	wrong := c
	wrong.db = c.db + "-absent"
	expectError(wrong.run(args...), "DATABASE_MISMATCH")
	_, statErr := os.Stat(wrong.db)
	require(os.IsNotExist(statErr), "a mismatched retry created a new target")
	owner, _, pending := pausedWrite(c, faultBinary, "after", args)
	interrupt(owner, pending)
	saved := write(c, args...)
	require(saved.Replayed, "lost experience acknowledgment created a second episode")
	current := status(c)
	require(current.InstanceID != owner.InstanceID && current.DatabaseID == owner.DatabaseID, "replay opened the wrong database")
	shutdown(c)
	readArgs := []string{"experience", "read", "--project", "A", "--id", saved.ID}
	packet := decode[protocol.ExperienceReadResult](c.run(readArgs...))
	var episode struct {
		ID             string                            `json:"id"`
		TaskID         string                            `json:"task_id"`
		Goal           string                            `json:"goal"`
		Context        protocol.TaskContext              `json:"context"`
		ContextOrigins map[string]protocol.ContextOrigin `json:"context_origins"`
		HostSessionID  string                            `json:"host_session_id"`
	}
	check(json.Unmarshal(packet.Experience, &episode))
	require(episode.ID == saved.ID && episode.TaskID == request.TaskID && episode.Goal == request.Goal && episode.Context["native_library.available"] == false && episode.ContextOrigins["native_library.available"] == request.ContextOrigins["native_library.available"] && episode.HostSessionID == session, "reopened episode lost task, context or origin: %+v", episode)
	require(!packet.Truncated && slices.Equal(packet.EvidenceIDs, request.EvidenceIDs) && len(packet.Attempts) == 0 && len(packet.Assessments) == 0 && len(packet.Applications) == 0, "termination invented an outcome or lost references: %+v", packet)
	expectError(c.run("experience", "read", "--project", "B", "--id", saved.ID), "NOT_FOUND")
	request.Goal = "Changed intent"
	args[5] = saveLearningRequest(c.db+"-altered.json", request)
	expectError(c.run(args...), "IDEMPOTENCY_CONFLICT")
	request.Key = "other-source"
	request.EvidenceIDs = []string{foreign.ID}
	args[5] = saveLearningRequest(c.db+"-foreign.json", request)
	expectError(c.run(args...), "NOT_FOUND")
	request.Key, request.EvidenceIDs = "intent-as-observation", []string{saved.ID}
	args[5] = saveLearningRequest(c.db+"-intent-source.json", request)
	expectError(c.run(args...), "NOT_FOUND")
	queryIDs(queryText(c, "relocatable", "text", "5", "--project", "A"), saved.ID)
	verifyExecutionAssessments(c, faultBinary, saved.ID, ev.ID)
	verifyBundlePreparation(c, faultBinary, saved.ID, ev.ID, foreign.ID)
	shutdown(c)
}

package main

import (
	"encoding/json"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func verifyCandidateSubmission(c cli, faultBinary string, bundle protocol.LearningPrepareResult) {
	var evidence string
	for _, raw := range bundle.Records {
		var material struct{ Kind, Status, ID string }
		check(json.Unmarshal(raw, &material))
		if material.Kind == "evidence" && material.Status == "active" {
			evidence = material.ID
			break
		}
	}
	require(evidence != "", "missing active check in prepared episode")
	proposal := protocol.LearningSubmitRequest{
		Key: "candidate-1", ExperienceID: bundle.ExperienceID,
		KnowledgeProposal: protocol.KnowledgeProposal{
			Scope: "project:A", KnowledgeKind: "warning", Statement: "Check for the package resource after relocation.",
			AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{},
			VerificationRecipe: []string{"Read the installed resource."}, SupportingEvidenceIDs: []string{evidence}, ContraryEvidenceIDs: []string{},
			Rationale: "The second execution read the included resource.", Limitations: []string{"One observed package."},
			Producer: protocol.Producer{Agent: "acceptance", PromptVersion: "1", Source: "Fixture check comparison"}, SourceSnapshot: bundle.SourceSnapshot,
		},
	}
	request := c.db + "-submit.json"
	pin := status(c).DatabaseID
	args := []string{"learning", "submit", "--project", "A", "--request", saveLearningRequest(request, proposal), "--database-id", pin}
	shutdown(c)
	owner, _, pending := pausedWrite(c, faultBinary, "after", args)
	interrupt(owner, pending)
	candidate := write(c, args...)
	require(candidate.Replayed, "saved submission was duplicated on retry")
	history := decode[protocol.HistoryResult](c.run("history", "--project", "A", "--id", candidate.ID))
	require(history.Memory.Type == "lesson_proposal" && history.Candidate != nil && history.Candidate.Lifecycle == "candidate" &&
		history.Candidate.SourceSnapshot == bundle.SourceSnapshot && slices.Equal(history.Candidate.SupportingEvidenceIDs, []string{evidence}), "uninspectable structured candidate: %+v", history)
	expectError(c.run("history", "--project", "B", "--id", candidate.ID), "NOT_FOUND")
	expectError(c.run("link", "--project", "A", "--key", "forge-contrary", "--from", candidate.ID, "--to", evidence, "--type", "contrary_evidence", "--source", "generic link"), "NOT_FOUND")
	expectError(c.run("publish", "--project", "A", "--key", "publish-unreviewed", "--proposal", candidate.ID, "--text", "Public claim", "--source", "Test", "--approve"), "NOT_FOUND")
	proposal.Statement = "An amended warning."
	saveLearningRequest(request, proposal)
	expectError(c.run(args...), "IDEMPOTENCY_CONFLICT")
	proposal.Key = "changed-intent"
	saveLearningRequest(request, proposal)
	expectError(c.run(args...), "STALE_SNAPSHOT")
	verifyAssistedQualification(c, faultBinary, candidate.ID, bundle.SourceSnapshot, evidence)
}

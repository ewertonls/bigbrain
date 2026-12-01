package main

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

type revisionDraft struct {
	id, snapshot, episode, statement string
}

func (t revisionTrial) episode(key, goal, mode string, evidence []string) string {
	return write(t.cli, t.command("experience", "start", key+"-episode", protocol.ExperienceStartRequest{
		Scope: revisionScope, Key: key + "-episode", TaskID: key, Goal: goal, EvidenceIDs: evidence, StartedAt: revisionTime,
		Producer: protocol.Producer{Agent: "acceptance", Source: "Release fixture", PromptVersion: "1"},
		Context:  protocol.TaskContext{"target.os": "linux", "deployment.mode": mode}, ContextOrigins: map[string]protocol.ContextOrigin{
			"target.os": {Origin: "user_statement", Source: "Release target"}, "deployment.mode": {Origin: "user_statement", Source: "Packaging request"},
		},
	})...).ID
}

// This executable carries the same bytes as the external resource. Moving only
// the executable and running it demonstrates the exception to the first warning.
func (t revisionTrial) checkEmbeddedResource(label string) protocol.EvidenceRecordRequest {
	stage, installed := t.db+"-stage-"+label, t.db+"-installed-"+label
	check(os.Mkdir(stage, 0700))
	check(os.WriteFile(filepath.Join(stage, "reader"), []byte("#!/bin/sh\nprintf '%s\\n' 'package resource'\n"), 0700))
	check(os.Rename(stage, installed))
	cmd := exec.Command(filepath.Join(installed, "reader"))
	cmd.Dir = installed
	output, err := cmd.Output()
	check(err)
	require(string(output) == "package resource\n", "embedded reader produced %q", output)
	_, err = os.Stat(filepath.Join(installed, "resource"))
	require(os.IsNotExist(err), "embedded reader had an external resource: %v", err)
	artifact := t.db + "-" + label + ".log"
	check(os.WriteFile(artifact, output, 0600))
	return protocol.EvidenceRecordRequest{Scope: revisionScope, Key: label + "-proof", Text: "The relocated embedded reader printed its resource without an external file.",
		Origin: "tool_result", Source: artifact, EvidenceGroupID: label, ObservedAt: revisionTime,
		CheckReceipt: &protocol.CheckReceipt{ExecutionID: label, CheckDescription: "Run the standalone reader outside the build directory", ArtifactRef: artifact},
	}
}

func (t revisionTrial) propose(label, statement string, base *protocol.KnowledgeBase) revisionDraft {
	mode, rationale := "external", "Reading the resource from the relocated package failed when its file was missing."
	exclusions := []protocol.Condition{}
	var observed protocol.EvidenceRecordRequest
	if base == nil {
		observed = checkPackagedResource(t.cli, label, revisionTime, false)
	} else {
		mode, rationale = "embedded", "A relocated reader with an embedded resource produced the expected bytes without an external file. Limit the warning to packages that need the file."
		exclusions = append(exclusions, protocol.Condition{Field: "deployment.mode", Op: "eq", Value: mode})
		observed = t.checkEmbeddedResource(label)
	}
	proof := write(t.cli, t.command("evidence", "record", label+"-proof", observed)...).ID
	episode := t.episode(label, "Check how the installed package reads its resource.", mode, []string{proof})
	bundle := t.prepare(episode, base)
	proposal := protocol.LearningSubmitRequest{Key: label + "-draft", ExperienceID: episode, KnowledgeProposal: protocol.KnowledgeProposal{
		Scope: revisionScope, Base: base, KnowledgeKind: "warning", Statement: statement, AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"},
		ExcludedWhen: exclusions, VerificationRecipe: []string{"Read the resource from the relocated release."}, SupportingEvidenceIDs: []string{proof}, ContraryEvidenceIDs: []string{},
		Rationale: rationale, Limitations: []string{"Measured with the fixture reader."}, Producer: protocol.Producer{Agent: "acceptance", PromptVersion: "1", Source: "Relocated reader trial"}, SourceSnapshot: bundle.SourceSnapshot,
	}}
	id := write(t.cli, t.command("learning", "submit", label+"-draft", proposal)...).ID
	return revisionDraft{id: id, snapshot: bundle.SourceSnapshot, episode: episode, statement: statement}
}

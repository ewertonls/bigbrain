package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const revisionScope = "project:A"
const revisionTime = "2026-10-02T10:00:00Z"

type revisionTrial struct {
	cli
	pin string
}

func (t revisionTrial) command(group, action, file string, request any) []string {
	return []string{group, action, "--project", "A", "--database-id", t.pin, "--request", saveLearningRequest(t.db+"-"+file+".json", request)}
}

func (t revisionTrial) prepare(episode string, base *protocol.KnowledgeBase) protocol.LearningPrepareResult {
	args := []string{"learning", "prepare", "--project", "A", "--experience", episode}
	if base != nil {
		args = append(args, "--knowledge", base.KnowledgeID, "--expected-revision", strconv.FormatInt(base.ExpectedRevision, 10))
	}
	bundle := decode[protocol.LearningPrepareResult](t.run(args...))
	require(!bundle.Truncated, "incomplete fixture material for %s", episode)
	return bundle
}

func (t revisionTrial) advice(mode string) protocol.TaskAdviceResult {
	task := protocol.TaskAdviceRequest{
		Scope: revisionScope, TaskID: "target-package", Goal: "Check the resource in the relocated Linux package",
		Context: protocol.TaskContext{"target.os": "linux", "deployment.mode": mode}, ContextOrigins: map[string]protocol.ContextOrigin{
			"target.os": {Origin: "user_statement", Source: "Release target"}, "deployment.mode": {Origin: "user_statement", Source: "Packaging request"},
		}, MaxContentBytes: 8192, MaxItems: 5,
	}
	return decode[protocol.TaskAdviceResult](t.run("advise", "--project", "A", "--task", saveLearningRequest(t.db+"-intent.json", task)))
}

func (t revisionTrial) checkAdvice(family string, ordinal int64, current string, excluded ...string) protocol.TaskAdviceResult {
	packet := t.advice("external")
	require(len(packet.Items) == 1, "expected only the current revision in advice: %+v", packet)
	item := packet.Items[0]
	require(item.KnowledgeID == family && item.Revision == ordinal && item.Disposition == "recommended" &&
		item.Statement == current && strings.Contains(packet.Content, current), "lost current advice: %+v", packet)
	for _, other := range excluded {
		require(!strings.Contains(packet.Content, other), "stale or pending proposal in advice: %+v", packet)
	}
	return packet
}

func verifyAdviceRevisionHistory(c cli) {
	c.env = append(c.env, "BIGBRAIN_VECTOR_INDEX=off")
	queryIDs(query(c, "--project", "A", "--id", "revision-preflight"))
	defer shutdown(c)
	t := revisionTrial{cli: c, pin: status(c).DatabaseID}
	policy := filepath.Join(c.db, "review-policy.json")
	check(os.WriteFile(policy, []byte(`{"policy_version":"release-policy","grants":[{"scope":"project:A","reviewer":"release-review","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]}]}`), 0600))
	reviewer := protocol.ReviewAttribution{Reviewer: "release-review", PolicyVersion: "release-policy", ReviewedAt: revisionTime}
	const original = "Ship the external resource file with each Linux package."
	first := t.propose("initial", original, nil)
	approve := t.command("learning", "review", "approve", protocol.KnowledgeQualifyRequest{
		Scope: revisionScope, Key: "approve", ProposalID: first.id, SourceSnapshot: first.snapshot, Decision: "accept",
		Rationale: "The external resource reader failed after relocation without its file.", ReviewAttribution: reviewer,
	})
	family := write(c, approve...).ID
	firstAdvice := t.checkAdvice(family, 1, original)
	checkUse := t.applyFirstRevision(firstAdvice)
	base := &protocol.KnowledgeBase{KnowledgeID: family, ExpectedRevision: 1}
	edits := []revisionDraft{
		t.propose("reader-a", "Ship the resource file for Linux releases that open it externally.", base),
		t.propose("reader-b", "Include the resource file in the Linux package when its reader needs an external file.", base),
	}
	t.checkAdvice(family, 1, original, edits[0].statement, edits[1].statement)
	var commands [2][]string
	for i, edit := range edits {
		commands[i] = t.command("knowledge", "revise", edit.id, protocol.KnowledgeReviseRequest{
			Scope: revisionScope, Key: "accept-" + edit.id, KnowledgeID: family, ExpectedRevision: 1,
			ProposalID: &edit.id, SourceSnapshot: edit.snapshot, Review: reviewer,
		})
	}
	left, right := runAsync(c, commands[0]...), runAsync(c, commands[1]...)
	results := [2]invocation{<-left, <-right}
	winner := 0
	if results[0].envelope.Error != nil {
		winner = 1
	}
	changed := decode[writeResult](results[winner])
	require(changed.ID != "" && changed.ID != family && !changed.Replayed, "edit did not create its own revision: %+v", changed)
	loser := 1 - winner
	expectError(results[loser], "STALE_REVISION")
	expectError(c.run(commands[loser]...), "STALE_REVISION")
	t.checkAdvice(family, 2, edits[winner].statement, original, edits[loser].statement)
	assertNoDirectAdvice(t.advice("embedded"), "CONTEXT_MISMATCH")

	prepareRestore := []string{"knowledge", "prepare-restore", "--id", family, "--expected-revision", "2", "--revert-revision", "1"}
	expectError(c.run(append(prepareRestore, "--project", "B")...), "NOT_FOUND")
	material := decode[protocol.LearningPrepareResult](c.run(append(prepareRestore, "--project", "A")...))
	require(!material.Truncated && material.ExperienceID == first.episode && material.Base != nil &&
		material.Base.KnowledgeID == family && material.Base.ExpectedRevision == 2, "wrong restore material: %+v", material)
	rollback := protocol.KnowledgeReviseRequest{Scope: revisionScope, Key: "restore-original", KnowledgeID: family, ExpectedRevision: 2,
		RevertRevision: new(int64(1)), Review: reviewer, SourceSnapshot: material.SourceSnapshot}
	wrong := rollback
	wrong.SourceSnapshot = strings.Repeat("0", 64)
	expectError(c.run(t.command("knowledge", "revise", "stale-material", wrong)...), "STALE_SNAPSHOT")
	unauthorized := rollback
	unauthorized.Review.Reviewer = "reader"
	expectError(c.run(t.command("knowledge", "revise", "unapproved", unauthorized)...), "REVIEW_REQUIRED")
	restore := t.command("knowledge", "revise", "restore", rollback)
	restored := write(c, restore...)
	require(!restored.Replayed && restored.ID != changed.ID && restored.ID != family, "rollback reused a revision: %+v", restored)
	shutdown(c)

	for _, receipt := range []struct {
		args []string
		id   string
	}{{approve, family}, {commands[winner], changed.ID}, {restore, restored.ID}} {
		retry := write(c, receipt.args...)
		require(retry.ID == receipt.id && retry.Replayed, "restart lost a creation receipt: %+v", retry)
	}
	expectError(c.run(commands[loser]...), "STALE_REVISION") // rev 1's content is back under a new ordinal.
	expectError(c.run(append(prepareRestore, "--project", "A")...), "STALE_REVISION")
	wrong = rollback
	wrong.Key = "stale-rollback"
	expectError(c.run(t.command("knowledge", "revise", "stale-rollback", wrong)...), "STALE_REVISION")
	wrong = rollback
	wrong.Review.ReviewedAt = "2026-10-03T10:00:00Z"
	expectError(c.run(t.command("knowledge", "revise", "altered-key", wrong)...), "IDEMPOTENCY_CONFLICT")
	read := []string{"knowledge", "read", "--project", "A", "--id", family}
	for i, statement := range []string{original, edits[winner].statement, original} {
		ordinal := int64(i + 1)
		readBack := decode[protocol.KnowledgeReadResult](c.run(append(read, "--revision", strconv.Itoa(i+1))...))
		rev := readBack.Revision
		require(rev.KnowledgeID == family && rev.Revision == ordinal && rev.Statement == statement && readBack.SupportStatus == "current", "lost historical material: %+v", readBack)
		if ordinal == 3 {
			require(rev.Lifecycle == "qualified" && rev.RevertRevision != nil && *rev.RevertRevision == 1 && rev.Review == reviewer && len(rev.ExcludedWhen) == 0,
				"rollback lost its origin, restored conditions or review: %+v", rev)
		} else {
			require(rev.Lifecycle == "superseded" && rev.RevertRevision == nil, "incorrect historical lifecycle: %+v", rev)
		}
	}
	t.checkAdvice(family, 3, original, edits[0].statement, edits[1].statement)
	expectError(c.run("knowledge", "read", "--project", "B", "--include-global", "--id", family, "--revision", "3"), "NOT_FOUND")
	checkUse()

	remove := t.command("knowledge", "delete", "erase", protocol.MemoryWriteRequest{Scope: revisionScope, Key: "erase", ID: family})
	write(c, remove...)
	shutdown(c)
	for _, args := range [][]string{approve, commands[winner], restore} {
		expectError(c.run(args...), "RESOURCE_DELETED")
	}
	for _, ordinal := range []string{"1", "2", "3"} {
		expectError(c.run(append(read, "--revision", ordinal)...), "NOT_FOUND")
	}
	require(len(t.advice("external").Items) == 0 && write(c, remove...).Replayed, "deleted advice returned or deletion receipt was lost")
	checkUse()
}

func (t revisionTrial) applyFirstRevision(packet protocol.TaskAdviceResult) func() {
	item := packet.Items[0]
	episode := t.episode("target-package", "Check the resource in the relocated Linux package", "external", []string{})
	attempt := write(t.cli, t.command("experience", "attempt", "target-attempt", protocol.AttemptRecordRequest{
		Scope: revisionScope, Key: "target-attempt", ExperienceID: episode, Approach: "Include the external resource and read it after relocation.", EvidenceIDs: []string{},
	})...).ID
	const app = "target-install"
	event := write(t.cli, t.command("application", "record", "target-use", protocol.ApplicationRecordRequest{
		Scope: revisionScope, Key: "target-use", ApplicationID: app, ExperienceID: episode, AttemptID: attempt, KnowledgeID: item.KnowledgeID, KnowledgeRevision: item.Revision,
		State: "applied", ContextFingerprint: packet.ContextFingerprint, RecordedAt: revisionTime, TransitionReason: "The release uses an external resource.",
	})...).ID
	measured := checkPackagedResource(t.cli, "target-success", revisionTime, true)
	measured.EvidenceGroupID = attempt
	proof := write(t.cli, t.command("evidence", "record", "target-proof", measured)...).ID
	outcome := write(t.cli, t.command("application", "outcome", "target-outcome", protocol.OutcomeAssessRequest{
		Scope: revisionScope, Key: "target-outcome", TargetKind: "application", TargetID: app, ExecutionID: measured.CheckReceipt.ExecutionID, Result: "success", ObservedAt: revisionTime,
		Utility: "unknown", UtilityEvidenceIDs: []string{}, Verification: protocol.Verification{Kind: "deterministic_check", Assessor: "runner", CheckDescription: packagingCheck, EvidenceIDs: []string{proof}},
	})...).ID
	return func() {
		h := decode[protocol.ExperienceReadResult](t.run("experience", "read", "--project", "A", "--id", episode))
		require(!h.Truncated && len(h.Applications) == 1 && len(h.Assessments) == 1, "a revision copied or lost the original use or outcome: %+v", h)
		var use protocol.ApplicationReadRecord
		var result protocol.OutcomeReadRecord
		check(json.Unmarshal(h.Applications[0], &use))
		check(json.Unmarshal(h.Assessments[0], &result))
		require(use.ID == event && use.KnowledgeID == item.KnowledgeID && use.KnowledgeRevision == 1 && use.ApplicationID == app && use.Current &&
			result.ID == outcome && result.TargetID == app && result.IndependentlyVerified && result.Result == "success" && result.ExecutionID == measured.CheckReceipt.ExecutionID,
			"original use or measured outcome changed identity: %+v %+v", use, result)
	}
}

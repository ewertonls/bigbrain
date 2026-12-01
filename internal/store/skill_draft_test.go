package store

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func skillDraftRequest(scope, family string) protocol.SkillDraftRequest {
	task := adviceRequest("Prepare the installed package")
	task.Scope = scope
	task.Context = protocol.TaskContext{"build.linkage": "dynamic-native"}
	task.ContextOrigins = map[string]protocol.ContextOrigin{"build.linkage": {Origin: "tool_result", Source: "Loader inspection"}}
	inputs := protocol.ProcedureBindings{"artifact": "bin/tool", "line_count": 1}
	return protocol.SkillDraftRequest{Scope: scope, Visibility: "local", KnowledgeID: family, Revision: 1,
		Task: protocol.ProcedureAdviceRequest{TaskAdviceRequest: task, ProcedureParameters: &inputs}}
}

func requireDraftRefusal(t *testing.T, db *Store, r protocol.SkillDraftRequest, disposition, reason string, missing ...string) {
	t.Helper()
	got, err := db.PrepareSkillDraft(r)
	if err != nil || got.Disposition != disposition || !slices.Contains(got.Reasons, reason) ||
		!slices.Equal(got.MissingFields, missing) || got.Revision != nil || got.Results != nil {
		t.Fatalf("%s: %+v, %v", reason, got, err)
	}
}

func TestSkillDraftExactGatesAndTargetResults(t *testing.T) {
	q := pendingProcedure(t)
	r := skillDraftRequest(q.review.Scope, q.review.ProposalID)
	requireDraftRefusal(t, q.db, r, "withheld", "PROCEDURE_UNAVAILABLE")
	grantProcedure(t, q)
	family, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	r.KnowledgeID = family.ID
	ready := func(counts protocol.TransferResults) []byte {
		t.Helper()
		d, err := q.db.PrepareSkillDraft(r)
		counts.Scope = r.Scope
		if err != nil || d.Disposition != "recommended" || d.Revision == nil || d.Results == nil ||
			d.Revision.KnowledgeID != r.KnowledgeID || d.Revision.Revision != r.Revision || *d.Results != counts {
			t.Fatalf("exact draft: %+v %+v, expected %+v, %v", d, d.Results, counts, err)
		}
		b, err := json.Marshal(d.Revision)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	none := protocol.TransferResults{State: "untested"}
	initial := ready(none)
	r.Revision = 2
	requireDraftRefusal(t, q.db, r, "withheld", "REVISION_NOT_CURRENT")
	r.Revision = 1
	foreign := skillDraftRequest("project:B", family.ID)
	foreign.Task.IncludeGlobal = true
	requireDraftRefusal(t, q.db, foreign, "withheld", "PROCEDURE_UNAVAILABLE")
	r.Task.Context["build.linkage"] = "static"
	requireDraftRefusal(t, q.db, r, "withheld", "CONTEXT_MISMATCH")
	r.Task.Context, r.Task.ContextOrigins = protocol.TaskContext{}, map[string]protocol.ContextOrigin{}
	delete(*r.Task.ProcedureParameters, "line_count")
	requireDraftRefusal(t, q.db, r, "conditional", "PARAMETER_MISSING", "build.linkage", "procedure_parameters.line_count")
	(*r.Task.ProcedureParameters)["line_count"] = "one"
	requireDraftRefusal(t, q.db, r, "withheld", "PARAMETER_MISMATCH")
	r = skillDraftRequest(q.review.Scope, family.ID)

	observed := "2026-11-30T14:00:00Z"
	check, err := q.db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: r.Scope, Key: "draft-check", Text: "One line", Origin: "tool_result",
		Source: "Test runner", EvidenceGroupID: "independent trial", ObservedAt: observed,
		CheckReceipt: &protocol.CheckReceipt{ExecutionID: "new-run", CheckDescription: "Inspect the installed version", ArtifactRef: "output.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	newEpisode := experienceFixture(check.ID)
	newEpisode.Key = "target-episode"
	episode, err := q.db.StartExperience(newEpisode)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := q.db.RecordAttempt(protocol.AttemptRecordRequest{Scope: r.Scope, Key: "target-attempt", ExperienceID: episode.ID,
		Approach: "Try the reviewed check", EvidenceIDs: []string{check.ID}})
	if err != nil {
		t.Fatal(err)
	}
	use := protocol.ApplicationRecordRequest{Scope: r.Scope, Key: "seen", ApplicationID: "declined", ExperienceID: episode.ID, AttemptID: attempt.ID,
		KnowledgeID: family.ID, KnowledgeRevision: 1, State: "seen", ContextFingerprint: "observed-task", TransitionReason: "Received guidance", RecordedAt: observed}
	seen, err := q.db.RecordApplication(use)
	if err != nil {
		t.Fatal(err)
	}
	ready(none)
	use.Key, use.State, use.PreviousEventID = "skipped", "skipped", &seen.ID
	if _, err := q.db.RecordApplication(use); err != nil {
		t.Fatal(err)
	}
	ready(none)
	use.Key, use.ApplicationID, use.State, use.PreviousEventID = "apply", "used", "applied", nil
	if _, err := q.db.RecordApplication(use); err != nil {
		t.Fatal(err)
	}
	// Historical local heads have no explicit knowledge_scope.
	spikeQuery(t, q.db, "MATCH(a:LearningApplication {id:$id}) SET a.knowledge_scope=NULL;", map[string]any{"id": applicationKey(r.Scope, use.ApplicationID)})
	ready(protocol.TransferResults{State: "untested", Applications: 1, Episodes: 1})
	assessment := protocol.OutcomeAssessRequest{Scope: r.Scope, Key: "assessment", TargetKind: "application", TargetID: use.ApplicationID, ExecutionID: "new-run",
		Result: "success", ObservedAt: observed, Utility: "unknown", UtilityEvidenceIDs: []string{}, Verification: protocol.Verification{Kind: "deterministic_check",
			Assessor: "runner", CheckDescription: "Inspect the installed version", EvidenceIDs: []string{check.ID}}}
	first, err := q.db.AssessOutcome(assessment)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ready(protocol.TransferResults{State: "observed", Applications: 1, Episodes: 1, VerifiedSuccess: 1}), initial) {
		t.Fatal("target observation changed the reviewed procedure")
	}
	assessment.Key, assessment.Result, assessment.SupersedesAssessmentID = "correction", "partial", &first.ID
	if _, err := q.db.AssessOutcome(assessment); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ready(protocol.TransferResults{State: "observed", Applications: 1, Episodes: 1, VerifiedPartial: 1}), initial) {
		t.Fatal("target correction changed the reviewed procedure")
	}
	other := candidateEvidenceForTest(t, q.db, "An incompatible observation", "tool_result")
	reconcileConflictFixture(t, q.db, r.Scope, "pending-conflict", q.source, other, "disputed", "", false)
	requireDraftRefusal(t, q.db, r, "withheld", "CONFLICT_UNRESOLVED")
	if _, err := q.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: r.Scope, ID: q.source, Key: "invalidate"}, Reason: "Withdrawn", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	requireDraftRefusal(t, q.db, r, "withheld", "EVIDENCE_STALE")
}

func TestPortableSkillDraftSurvivesOriginErasure(t *testing.T) {
	q, pub := procedurePublicationFixture(t)
	published, err := q.db.PublishProcedure(pub)
	if err != nil {
		t.Fatal(err)
	}
	r := skillDraftRequest("project:B", published.ID)
	r.Visibility, r.Task.IncludeGlobal = "portable", true
	r.Task.Context["target.os"] = "linux"
	r.Task.ContextOrigins["target.os"] = protocol.ContextOrigin{Origin: "tool_result", Source: "Target platform"}
	(*r.Task.ProcedureParameters)["package"] = "test-package"
	read := func() []byte {
		t.Helper()
		d, err := q.db.PrepareSkillDraft(r)
		if err != nil || d.Disposition != "recommended" || d.Revision == nil || d.Revision.Scope != "global" ||
			d.Revision.KnowledgeID != published.ID || d.Revision.ApprovedSource != pub.PublicFields.ApprovedSource || d.Results == nil || d.Results.Scope != r.Scope {
			t.Fatalf("portable draft: %+v, %v", d, err)
		}
		wire, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{q.episode, pub.KnowledgeID, q.review.ProposalID, q.proposal.Statement, q.proposal.Procedure.SourceExample, q.review.Scope} {
			if bytes.Contains(wire, []byte(private)) {
				t.Fatalf("public result exposed %q", private)
			}
		}
		return wire
	}
	before := read()
	bad := r
	bad.Visibility = "local"
	requireDraftRefusal(t, q.db, bad, "withheld", "PROCEDURE_UNAVAILABLE")
	if _, err := q.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: q.review.Scope, ID: pub.KnowledgeID, Key: "erase-local"}); err != nil {
		t.Fatal(err)
	}
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if !bytes.Equal(before, read()) {
		t.Fatal("private erasure or restart changed the portable draft view")
	}
}

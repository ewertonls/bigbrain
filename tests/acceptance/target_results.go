package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func verifyTargetResults(c cli) {
	c.env = append(c.env, "BIGBRAIN_VECTOR_INDEX=off")
	queryIDs(query(c, "--project", "A", "--id", "transfer-preflight"))
	defer shutdown(c)
	t := revisionTrial{cli: c, pin: status(c).DatabaseID}
	grant := []byte(`{"policy_version":"release-v1","grants":[{"scope":"project:A","reviewer":"release-review","reviewer_origin":"human","knowledge_kinds":["warning"]}]}`)
	for _, policy := range []string{"review-policy.json", "publication-policy.json"} {
		check(os.WriteFile(filepath.Join(c.db, policy), grant, 0600))
	}
	reviewer := protocol.ReviewAttribution{Reviewer: "release-review", PolicyVersion: "release-v1", ReviewedAt: revisionTime}
	draft := t.propose("origin", "Check the Linux package resource file after relocation.", nil)
	origin := write(c, t.command("learning", "review", "qualify", protocol.KnowledgeQualifyRequest{
		Scope: revisionScope, Key: "qualify", ProposalID: draft.id, SourceSnapshot: draft.snapshot,
		ReviewAttribution: reviewer, Decision: "accept", Rationale: "The relocated reader could not open its external file.",
	})...).ID
	fields := protocol.PublicKnowledgeFields{KnowledgeKind: "warning", Statement: "Check the packaged resource after relocation.",
		AppliesWhen:        protocol.Condition{Field: "build.linkage", Op: "eq", Value: "dynamic-native"},
		ExcludedWhen:       []protocol.Condition{{Field: "deployment.mode", Op: "eq", Value: "embedded"}},
		VerificationRecipe: []string{packagingCheck}, ApprovedSource: "Public packaging guide", Review: reviewer}
	publishFields := func(key string, f protocol.PublicKnowledgeFields) []string {
		release := protocol.KnowledgePublishRequest{Scope: revisionScope, Key: key, KnowledgeID: origin, ExpectedRevision: 1, PublicFields: f}
		preview := decode[protocol.KnowledgePublicationPreviewResult](c.run("knowledge", "preview-publication", "--project", "A", "--request", saveLearningRequest(c.db+"-"+key+"-preview.json", release.PreviewRequest())))
		release.SourceSnapshot = preview.SourceSnapshot
		return append(t.command("knowledge", "publish", key, release), "--approve")
	}
	publish := publishFields("publish", fields)
	public := write(c, publish...).ID
	// The same material can yield a separate public identity. A query that
	// matches both lets us observe rank and detect accidental pooling by origin.
	otherFields := fields
	otherFields.Statement = "Inspect unpacked assets."
	other := write(c, publishFields("asset-inspection", otherFields)...).ID

	emptyA := protocol.TransferResults{Scope: "project:A", State: "untested"}
	emptyB := protocol.TransferResults{Scope: "project:B", State: "untested"}
	a := transferProject{cli: c, name: "A", public: public, other: other}
	b := transferProject{cli: c, name: "B", public: public, other: other}
	aBefore, af := a.packet(emptyA)
	bBefore, bf := b.packet(emptyB)
	bViews := func() []json.RawMessage {
		return publicTargetViews(c, public, fields, []string{draft.id, draft.episode, origin, c.db})
	}
	preUse := bViews()
	aUse := a.apply(af, true)
	aStats := protocol.TransferResults{Scope: emptyA.Scope, State: "observed", Applications: 1, Episodes: 1, VerifiedSuccess: 1, Helpful: 1}
	aAfter, assessedA := a.packet(aStats)
	require(!bytes.Equal(aAfter, aBefore) && assessedA != af, "A's verified use did not change its packet and fingerprint")
	stillB, _ := b.packet(emptyB)
	require(bytes.Equal(stillB, bBefore), "A's use changed B's untested packet")
	for i, view := range bViews() {
		require(bytes.Equal(view, preUse[i]), "A's use changed B's public read or context control %d", i)
	}

	bUse := b.apply(bf, false)
	bStats := protocol.TransferResults{Scope: emptyB.Scope, State: "observed", Applications: 1, Episodes: 1, VerifiedFailure: 1, Neutral: 1}
	_, failedB := b.packet(bStats)
	rerun := checkPackagedResource(c, "B-remediation", "2026-10-02T11:00:00Z", true)
	rerun.Scope, rerun.EvidenceGroupID = emptyB.Scope, bUse.request.AttemptID
	rerunProof := write(c, b.command("evidence", "record", rerun.Key, rerun)...).ID
	bOutcome := bUse.outcome
	bOutcome.ObservedAt = rerun.ObservedAt
	bOutcome.UtilityEvidenceIDs = []string{bUse.utilityProof, rerunProof}
	bOutcome.Key, bOutcome.SupersedesAssessmentID, bOutcome.Result = "B-correction", &bUse.assessment, "partial"
	bOutcome.Utility, bOutcome.UtilityRationale = "harmful", new("The release directory moved, but its missing resource required another packaging run.")
	correct := b.command("application", "outcome", bOutcome.Key, bOutcome)
	corrected := write(c, correct...).ID
	bStats.VerifiedFailure, bStats.Neutral, bStats.VerifiedPartial, bStats.Harmful = 0, 0, 1, 1
	bAfter, correctedB := b.packet(bStats)
	require(failedB != bf && correctedB != failedB, "B's fingerprint did not bind its own current assessment")
	stillA, _ := a.packet(aStats)
	require(bytes.Equal(stillA, aAfter), "B's failure or corrected assessment changed A's packet")
	postUse := bViews()
	shutdown(c)
	for _, receipt := range []struct {
		args []string
		id   string
	}{{aUse.applied, aUse.event}, {bUse.applied, bUse.event}, {bUse.assess, bUse.assessment}, {correct, corrected}} {
		retry := write(c, receipt.args...)
		require(retry.Replayed && retry.ID == receipt.id, "lost public application or assessment receipt after restart: %+v", retry)
	}
	checkTargetHistory(a, aUse, aUse.assessment, "success", "helpful", 1)
	checkTargetHistory(b, bUse, corrected, "partial", "harmful", 2)
	expectError(c.run("application", "read", "--project", "A", "--event", bUse.event), "NOT_FOUND")
	expectError(c.run("experience", "read", "--project", "B", "--id", aUse.episode), "NOT_FOUND")
	stillB, _ = b.packet(bStats)
	require(bytes.Equal(stillB, bAfter), "restart or replay changed B's packet")

	write(c, "invalidate", "--project", "A", "--id", aUse.utilityProof, "--key", "withdraw-A-utility", "--reason", "Local review withdrawn", "--source", "A release report")
	aStats.Helpful = 0
	a.packet(aStats)
	private := decode[protocol.HistoryResult](c.run("history", "--project", "A", "--id", draft.id)).Candidate
	require(private != nil && len(private.SupportingEvidenceIDs) == 1, "missing approved private citation: %+v", private)
	write(c, "delete", "--project", "A", "--id", private.SupportingEvidenceIDs[0], "--key", "withdraw-origin-proof")
	require(decode[protocol.KnowledgeReadResult](c.run("knowledge", "read", "--project", "A", "--id", origin)).SupportStatus == "stale", "origin withdrawal failed to change local support")
	shutdown(c)
	for i, view := range bViews() {
		require(bytes.Equal(view, postUse[i]), "A's withdrawn utility or origin changed B's public response %d", i)
	}
	stillB, _ = b.packet(bStats)
	require(bytes.Equal(stillB, bAfter), "withdrawn origin changed B's observed transfer")
	write(c, "knowledge", "delete", "--global", "--request", saveLearningRequest(c.db+"-withdraw.json", protocol.MemoryWriteRequest{Scope: "global", Key: "withdraw-release", ID: public}))
	shutdown(c)
	expectError(c.run(publish...), "RESOURCE_DELETED")
	for _, target := range []transferProject{a, b} {
		expectError(c.run("knowledge", "read", "--project", target.name, "--include-global", "--id", public), "NOT_FOUND")
		packet := decode[protocol.TaskAdviceResult](target.advice())
		require(!slices.ContainsFunc(packet.Items, func(it protocol.AdviceItem) bool { return it.KnowledgeID == public }), "withdrawn publication still selected in %s", target.name)
	}
	checkTargetHistory(b, bUse, corrected, "partial", "harmful", 2)
	newUse := bUse.request
	newUse.Key, newUse.ApplicationID = "B-after-withdrawal", "another-decision"
	expectError(c.run(b.command("application", "record", newUse.Key, newUse)...), "NOT_FOUND")
	write(c, "delete", "--project", "B", "--id", bUse.episode, "--key", "erase-B-episode")
	shutdown(c)
	expectError(c.run(bUse.applied...), "RESOURCE_DELETED")
	expectError(c.run(correct...), "RESOURCE_DELETED")
	checkTargetHistory(a, aUse, aUse.assessment, "success", "unknown", 1)
}

type transferProject struct {
	cli
	name, public, other string
}

func (p transferProject) command(group, action, key string, request any) []string {
	return []string{group, action, "--project", p.name, "--request", saveLearningRequest(p.db+"-"+key+".json", request)}
}

func (p transferProject) intent() protocol.TaskAdviceRequest {
	return protocol.TaskAdviceRequest{Scope: "project:" + p.name, IncludeGlobal: true, TaskID: "relocate", Goal: "Check the packaged resource and inspect unpacked assets after relocation.",
		Context:        protocol.TaskContext{"build.linkage": "dynamic-native", "deployment.mode": "external"},
		ContextOrigins: map[string]protocol.ContextOrigin{"build.linkage": {Origin: "user_statement", Source: "Release manifest"}, "deployment.mode": {Origin: "user_statement", Source: "Release manifest"}},
		MaxItems:       5, MaxContentBytes: 8192}
}

func (p transferProject) advice() invocation {
	return p.run("advise", "--project", p.name, "--task", saveLearningRequest(p.db+"-"+p.name+"-task.json", p.intent()))
}

func (p transferProject) packet(want protocol.TransferResults) (json.RawMessage, string) {
	raw := decode[json.RawMessage](p.advice())
	var result protocol.TaskAdviceResult
	check(json.Unmarshal(raw, &result))
	delivered := map[string]bool{}
	for _, item := range result.Items {
		if item.Scope != "global" {
			require(item.TransferResults == nil, "private revision carried a transfer summary: %s", raw)
			continue
		}
		expected := want
		if item.KnowledgeID == p.other {
			expected = protocol.TransferResults{Scope: want.Scope, State: "untested"}
		} else {
			require(item.KnowledgeID == p.public, "unexpected public guidance: %s", raw)
		}
		require(item.Revision == 1 && item.Disposition == "recommended" && len(item.VerificationRecipe) > 0 &&
			item.TransferResults != nil && *item.TransferResults == expected && strings.Contains(result.Content, expected.State), "wrong local transfer result for %s: %s", p.name, raw)
		require(!delivered[item.KnowledgeID], "duplicate public revision in the packet: %s", raw)
		delivered[item.KnowledgeID] = true
	}
	require(delivered[p.public] && delivered[p.other], "expected both published families in %s advice: %s", p.name, raw)
	return raw, result.ContextFingerprint
}

type transferUse struct {
	request                                  protocol.ApplicationRecordRequest
	outcome                                  protocol.OutcomeAssessRequest
	episode, event, assessment, utilityProof string
	applied, assess                          []string
}

func (p transferProject) apply(fingerprint string, includesFile bool) transferUse {
	task := p.intent()
	episode := write(p.cli, p.command("experience", "start", p.name+"-episode", protocol.ExperienceStartRequest{
		Scope: task.Scope, Key: p.name + "-episode", TaskID: task.TaskID, Goal: task.Goal, Context: task.Context, ContextOrigins: task.ContextOrigins,
		EvidenceIDs: []string{}, StartedAt: revisionTime, Producer: protocol.Producer{Agent: "release runner", PromptVersion: "1", Source: "Local release request"},
	})...).ID
	attempt := write(p.cli, p.command("experience", "attempt", p.name+"-attempt", protocol.AttemptRecordRequest{
		Scope: task.Scope, Key: p.name + "-attempt", ExperienceID: episode, Approach: "Read the resource from the relocated release.", EvidenceIDs: []string{},
	})...).ID
	// Two independent project owners can choose the same stable decision ID.
	app := protocol.ApplicationRecordRequest{Scope: task.Scope, Key: p.name + "-apply", ExperienceID: episode, AttemptID: attempt, ApplicationID: "release-check",
		KnowledgeID: p.public, KnowledgeRevision: 1, State: "applied", ContextFingerprint: fingerprint, RecordedAt: revisionTime, TransitionReason: "Verify the installed resource on this target."}
	expectError(p.run(p.command("application", "record", p.name+"-no-opt-in", app)...), "NOT_FOUND")
	app.KnowledgeScope = "global"
	wrong := app
	wrong.KnowledgeRevision = 2
	expectError(p.run(p.command("application", "record", p.name+"-wrong-ordinal", wrong)...), "NOT_FOUND")
	use := transferUse{request: app, episode: episode, applied: p.command("application", "record", app.Key, app)}
	use.event = write(p.cli, use.applied...).ID
	altered := app
	altered.TransitionReason = "A different decision."
	expectError(p.run(p.command("application", "record", p.name+"-altered", altered)...), "IDEMPOTENCY_CONFLICT")

	measurement := checkPackagedResource(p.cli, p.name+"-run", revisionTime, includesFile)
	measurement.Scope, measurement.EvidenceGroupID = task.Scope, attempt
	proof := write(p.cli, p.command("evidence", "record", measurement.Key, measurement)...).ID
	info, err := os.Stat(p.db + "-relocated-" + p.name + "-run")
	check(err)
	require(info.IsDir(), "package directory was not relocated")
	utility, result, finding := "neutral", "failure", "The release directory moved. The suggested check reported the missing resource."
	if includesFile {
		utility, result, finding = "helpful", "success", "The suggested check confirmed the resource was installed and readable."
	}
	observed := protocol.EvidenceRecordRequest{Scope: task.Scope, Key: p.name + "-utility-proof", Origin: "tool_result", Text: finding, Source: measurement.Source,
		EvidenceGroupID: attempt, ObservedAt: revisionTime}
	use.utilityProof = write(p.cli, p.command("evidence", "record", observed.Key, observed)...).ID
	use.outcome = protocol.OutcomeAssessRequest{Scope: task.Scope, Key: p.name + "-outcome", TargetKind: "application", TargetID: app.ApplicationID,
		ExecutionID: measurement.CheckReceipt.ExecutionID, ObservedAt: revisionTime, Result: result, Utility: utility, UtilityAssessor: new("Target reviewer"), UtilityRationale: &finding,
		UtilityEvidenceIDs: []string{use.utilityProof}, Verification: protocol.Verification{Kind: "deterministic_check", CheckDescription: packagingCheck, Assessor: "release runner", EvidenceIDs: []string{proof}}}
	use.assess = p.command("application", "outcome", use.outcome.Key, use.outcome)
	use.assessment = write(p.cli, use.assess...).ID
	return use
}

func checkTargetHistory(p transferProject, use transferUse, lastID, result, utility string, count int) {
	app := decode[protocol.ApplicationReadResult](p.run("application", "read", "--project", p.name, "--id", use.request.ApplicationID))
	require(len(app.Events) == 1 && app.Events[0].ID == use.event && app.Events[0].Current && app.Events[0].KnowledgeScope == "global" &&
		app.Events[0].KnowledgeID == p.public && app.Events[0].KnowledgeRevision == 1 && app.Events[0].ExperienceID == use.episode,
		"lost published revision or returned another project's event: %+v", app)
	history := decode[protocol.ExperienceReadResult](p.run("experience", "read", "--project", p.name, "--id", use.episode))
	require(!history.Truncated && len(history.Applications) == 1 && len(history.Assessments) == count, "wrong target history: %+v", history)
	var effective []string
	for _, raw := range history.Assessments {
		var out protocol.OutcomeReadRecord
		check(json.Unmarshal(raw, &out))
		require(out.Scope == use.request.Scope && out.TargetID == use.request.ApplicationID, "foreign assessment: %s", raw)
		if out.Effective {
			require(out.Result == result && out.IndependentlyVerified && out.EffectiveUtility == utility, "lost current outcome or utility: %s", raw)
			effective = append(effective, out.ID)
		}
	}
	require(slices.Equal(effective, []string{lastID}), "expected one current target result, got %v", effective)
}

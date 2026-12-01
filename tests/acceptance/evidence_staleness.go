package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const privateResourceWarning = "Check the resource file in the relocated Linux package."

// Each mutation gets a fresh, eligible revision. In particular, direct deletion
// must make it stale even when the observation was never invalidated.
func verifyEvidenceStaleness(c cli, change string) {
	c.env = append(c.env, "BIGBRAIN_VECTOR_INDEX=off")
	queryIDs(query(c, "--project", "A", "--id", "staleness-preflight"))
	defer shutdown(c)
	t := revisionTrial{cli: c, pin: status(c).DatabaseID}
	grant := []byte(`{"policy_version":"release-v1","grants":[{"scope":"project:A","reviewer":"release-review","reviewer_origin":"human","knowledge_kinds":["warning"]}]}`)
	for _, name := range []string{"review-policy.json", "publication-policy.json"} {
		check(os.WriteFile(filepath.Join(c.db, name), grant, 0600))
	}
	reviewer := protocol.ReviewAttribution{Reviewer: "release-review", PolicyVersion: "release-v1", ReviewedAt: revisionTime}
	missing := checkPackagedResource(c, "missing-file", revisionTime, false)
	support := write(c, t.command("evidence", "record", "missing-file", missing)...).ID
	embedded := t.checkEmbeddedResource("embedded-reader")
	contraryArgs := t.command("evidence", "record", "embedded-reader", embedded)
	contrary := write(c, contraryArgs...).ID
	episode := t.episode("resource", "Check the installed resource.", "external", []string{support, contrary})

	assessment := func(measured protocol.EvidenceRecordRequest, proof, result string) protocol.OutcomeAssessRequest {
		id := measured.CheckReceipt.ExecutionID
		attempt := write(c, t.command("experience", "attempt", id+"-attempt", protocol.AttemptRecordRequest{
			Scope: revisionScope, Key: id + "-attempt", ExperienceID: episode, Approach: measured.CheckReceipt.CheckDescription, EvidenceIDs: []string{proof},
		})...).ID
		return protocol.OutcomeAssessRequest{Scope: revisionScope, Key: id + "-assessment", TargetKind: "attempt", TargetID: attempt,
			ExecutionID: id, ObservedAt: measured.ObservedAt, Result: result, Utility: "unknown", UtilityEvidenceIDs: []string{},
			Verification: protocol.Verification{Kind: "deterministic_check", Assessor: "release runner", CheckDescription: measured.CheckReceipt.CheckDescription, EvidenceIDs: []string{proof}}}
	}
	assess := func(outcome protocol.OutcomeAssessRequest) []string {
		return t.command("experience", "outcome", outcome.Key, outcome)
	}
	first := assessment(missing, support, "failure")
	if change == "correct-episode" {
		first.TargetKind, first.TargetID = "experience", episode
	}
	original := write(c, assess(first)...).ID
	// This attempt already exists when the reviewer approves the warning.
	// Its proof is not cited in either direction by the proposed revision.
	other := checkPackagedResource(c, "other-build", revisionTime, true)
	otherID := write(c, t.command("evidence", "record", "other-build", other)...).ID
	separate := assessment(other, otherID, "success")
	prior := write(c, assess(separate)...).ID
	material := t.prepare(episode, nil)
	proposal := protocol.LearningSubmitRequest{Key: "draft", ExperienceID: episode, KnowledgeProposal: protocol.KnowledgeProposal{
		Scope: revisionScope, KnowledgeKind: "warning", Statement: privateResourceWarning,
		AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{{Field: "deployment.mode", Op: "eq", Value: "embedded"}},
		SupportingEvidenceIDs: []string{support}, ContraryEvidenceIDs: []string{contrary}, Rationale: "The external file check failed. The embedded reader succeeded without that file.",
		VerificationRecipe: []string{packagingCheck}, Limitations: []string{"The release uses an external file."},
		Producer: protocol.Producer{Agent: "release runner", PromptVersion: "1", Source: "Local release trial"}, SourceSnapshot: material.SourceSnapshot}}
	candidate := write(c, t.command("learning", "submit", "draft", proposal)...).ID
	family := write(c, t.command("learning", "review", "qualify", protocol.KnowledgeQualifyRequest{Scope: revisionScope, Key: "qualify", ProposalID: candidate,
		SourceSnapshot: material.SourceSnapshot, Decision: "accept", Rationale: proposal.Rationale, ReviewAttribution: reviewer})...).ID

	// The legacy lesson derives from the raw counterexample. Only the reviewed
	// revision also depends on the assessed attempt with its cited proof.
	rawDraft := write(c, "consolidate", "--project", "A", "--key", "raw-draft", "--evidence", contrary).ID
	rawPublish := []string{"publish", "--project", "A", "--key", "raw-public", "--proposal", rawDraft, "--text", "Check the packaged resource.", "--source", "Public release manual", "--approve"}
	lesson := write(c, rawPublish...).ID
	fields := protocol.PublicKnowledgeFields{KnowledgeKind: "warning", Statement: "Check the package resource after relocation.",
		AppliesWhen: protocol.Condition{Field: "build.linkage", Op: "eq", Value: "dynamic-native"}, ExcludedWhen: []protocol.Condition{{Field: "deployment.mode", Op: "eq", Value: "embedded"}},
		VerificationRecipe: []string{packagingCheck}, ApprovedSource: "Public packaging guide", Review: reviewer}
	publish := protocol.KnowledgePublishRequest{Scope: revisionScope, Key: "public-warning", KnowledgeID: family, ExpectedRevision: 1, PublicFields: fields}
	preview := decode[protocol.KnowledgePublicationPreviewResult](c.run("knowledge", "preview-publication", "--project", "A", "--request", saveLearningRequest(c.db+"-preview.json", publish.PreviewRequest())))
	publish.SourceSnapshot = preview.SourceSnapshot
	structuredPublish := append(t.command("knowledge", "publish", "public-warning", publish), "--approve")
	public := write(c, structuredPublish...).ID

	private := []string{family, candidate, rawDraft, support, contrary, original, c.db}
	targetViews := stalenessTargetViews(c, lesson, public, fields, private)
	before := targetViews()
	verify := func(stale bool, notices map[string]string) {
		read := decode[protocol.KnowledgeReadResult](c.run("knowledge", "read", "--project", "A", "--id", family))
		require(read.Revision.KnowledgeID == family && read.Revision.Revision == 1 && read.Revision.Statement == privateResourceWarning,
			"%s changed the approved identity or text: %+v", change, read)
		if stale {
			packet := t.advice("external")
			assertNoDirectAdvice(packet, "EVIDENCE_STALE")
			require(read.SupportStatus == "stale" && !strings.Contains(packet.Content, privateResourceWarning), "%s returned a stale warning as fresh: %+v %+v", change, read, packet)
			require(len(packet.Items) == 1 && packet.Items[0].KnowledgeID == family && packet.Items[0].Revision == 1 &&
				packet.Items[0].Disposition == "withheld" && slices.Contains(packet.Items[0].Reasons, "EVIDENCE_STALE"), "%s lost the affected ordinal in advice: %+v", change, packet)
		} else {
			require(read.SupportStatus == "current", "%s marked an independent observation as material: %+v", change, read)
			t.checkAdvice(family, 1, privateResourceWarning)
		}
		checkOriginNotices(c, "A", notices)
		checkOriginNotices(c, "B", nil)
		for i, view := range targetViews() {
			require(bytes.Equal(view, before[i]), "%s private change affected project B response %d: %s -> %s", change, i, before[i], view)
		}
	}
	verify(false, nil)
	separate.Key, separate.SupersedesAssessmentID, separate.Result = "correct-uncited", &prior, "partial"
	write(c, assess(separate)...)
	verify(false, nil)
	later := checkPackagedResource(c, "independent-run", "2026-10-02T11:00:00Z", true)
	laterID := write(c, t.command("evidence", "record", "later-proof", later)...).ID
	independent := assessment(later, laterID, "success")
	unrelated := write(c, assess(independent)...).ID
	independent.Key, independent.SupersedesAssessmentID, independent.Result = "review-later-run", &unrelated, "partial"
	write(c, assess(independent)...)
	write(c, recordArgs("unrelated-record", "A different component passed its own release check.", "Unrelated local log", "--project", "A")...)
	verify(false, nil)

	notices := map[string]string{public: "knowledge_revision", lesson: "lesson"}
	erase := []string{"delete", "--project", "A", "--id", contrary, "--key", "erase-contrary"}
	var mutation []string
	switch change {
	case "invalidate":
		mutation = []string{"invalidate", "--project", "A", "--id", contrary, "--key", "invalidate-contrary", "--reason", "The reader used a previous build.", "--source", "Local investigation"}
	case "delete":
		mutation = erase
	case "correct", "correct-episode":
		first.Key, first.SupersedesAssessmentID, first.Result, first.ObservedAt = "review-original", &original, "partial", "2026-10-02T12:00:00Z"
		mutation = assess(first)
		delete(notices, lesson)
	}
	applied := write(c, mutation...)
	verify(true, notices)
	shutdown(c)
	retry := write(c, mutation...)
	require(!applied.Replayed && retry.Replayed && retry.ID == applied.ID, "%s lost its receipt after restart: %+v", change, retry)
	verify(true, notices)
	if first.SupersedesAssessmentID != nil {
		altered := first
		altered.Result = "unknown"
		expectError(c.run(assess(altered)...), "IDEMPOTENCY_CONFLICT")
		history := decode[protocol.ExperienceReadResult](c.run("experience", "read", "--project", "A", "--id", episode))
		var effective []string
		for _, raw := range history.Assessments {
			var event protocol.OutcomeReadRecord
			check(json.Unmarshal(raw, &event))
			if event.Effective && event.ExecutionID == first.ExecutionID && event.IndependentlyVerified {
				effective = append(effective, event.ID)
			}
		}
		require(!history.Truncated && len(history.Assessments) == 6 && slices.Equal(effective, []string{applied.ID}),
			"correction lost history or counted the original a second time: %+v", history)
	} else {
		write(c, erase...)
		expectError(c.run(contraryArgs...), "RESOURCE_DELETED")
		expectError(c.run("history", "--project", "A", "--id", contrary), "NOT_FOUND")
		verify(true, notices)
	}

	write(c, "delete", "--global", "--id", lesson, "--key", "withdraw-lesson")
	expectError(c.run(rawPublish...), "RESOURCE_DELETED")
	delete(notices, lesson)
	checkOriginNotices(c, "A", notices)
	write(c, "knowledge", "delete", "--global", "--request", saveLearningRequest(c.db+"-withdraw.json", protocol.MemoryWriteRequest{Scope: "global", Key: "withdraw-warning", ID: public}))
	shutdown(c)
	expectError(c.run(structuredPublish...), "RESOURCE_DELETED")
	checkOriginNotices(c, "A", nil)
	checkOriginNotices(c, "B", nil)
}

func stalenessTargetViews(c cli, lesson, public string, fields protocol.PublicKnowledgeFields, secrets []string) func() []json.RawMessage {
	// Give B a measured use and a second ranked text match so counts and
	// ordering participate in the byte comparison as well as the public text.
	target := write(c, recordArgs("target-check", "Check the packaged resource directory.", "Target trial", "--project", "B")...).ID
	link := write(c, "link", "--project", "B", "--key", "use", "--from", target, "--to", lesson, "--type", "applies", "--source", "Target trial").ID
	write(c, "feedback", "--project", "B", "--include-global", "--key", "measured", "--relationship", link, "--author", "Target reviewer", "--source", "Target trial")
	return func() []json.RawMessage {
		raw := decode[json.RawMessage](c.run("query", "--project", "B", "--include-global", "--mode", "text", "--text", "packaged resource", "--limit", "10"))
		var ranked matches
		check(json.Unmarshal(raw, &ranked))
		require(ranked.Count == 2 && len(ranked.Items) == 2 && ranked.Items[0].ID != ranked.Items[1].ID &&
			slices.ContainsFunc(ranked.Items, func(r result) bool { return r.ID == lesson }) &&
			slices.ContainsFunc(ranked.Items, func(r result) bool { return r.ID == target }), "target query lost public lesson or local observation: %s", raw)
		history := decode[json.RawMessage](c.run("history", "--project", "B", "--include-global", "--id", lesson))
		var h protocol.HistoryResult
		check(json.Unmarshal(history, &h))
		require(h.Memory.ID == lesson && len(h.Related) == 1 && h.Related[0].Path.RelationshipID == link &&
			h.Related[0].Path.ActivationCount != nil && *h.Related[0].Path.ActivationCount == 1, "target lost its measured use: %s", history)
		for _, value := range secrets {
			require(!bytes.Contains(raw, []byte(value)) && !bytes.Contains(history, []byte(value)), "legacy views exposed %q to B", value)
		}
		return append(publicTargetViews(c, public, fields, secrets), raw, history)
	}
}

func checkOriginNotices(c cli, project string, want map[string]string) {
	raw := decode[json.RawMessage](c.run("knowledge", "notices", "--project", project))
	var packet map[string]json.RawMessage
	check(json.Unmarshal(raw, &packet))
	require(len(packet) == 1 && packet["notices"] != nil, "unexpected notice packet in %s: %s", project, raw)
	var notices []map[string]string
	check(json.Unmarshal(packet["notices"], &notices))
	require(notices != nil && len(notices) == len(want), "unexpected number of notices in %s: %s", project, raw)
	seen := map[string]bool{}
	for _, notice := range notices {
		id := notice["publication_id"]
		require(!seen[id] && want[id] != "" && reflect.DeepEqual(notice, map[string]string{"publication_id": id, "publication_kind": want[id]}),
			"duplicate, unrelated or private notice fields in %s: %s", project, raw)
		seen[id] = true
	}
}

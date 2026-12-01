package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func verifyStructuredPublication(c cli) {
	c.env = append(c.env, "BIGBRAIN_VECTOR_INDEX=off")
	queryIDs(query(c, "--project", "A", "--id", "publication-preflight"))
	defer shutdown(c)
	t := revisionTrial{cli: c, pin: status(c).DatabaseID}
	// Both reviewers have local authority. Publication requires its own grant.
	check(os.WriteFile(filepath.Join(c.db, "review-policy.json"), []byte(`{"policy_version":"release-v1","grants":[{"scope":"project:A","reviewer":"Mira-Orchid","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]},{"scope":"project:A","reviewer":"Release board","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]}]}`), 0600))
	localReview := protocol.ReviewAttribution{Reviewer: "Mira-Orchid", PolicyVersion: "release-v1", ReviewedAt: revisionTime}
	first := t.propose("orchid-first", "Read the Orchid package resource after relocation.", nil)
	family := write(c, t.command("learning", "review", "initial-review", protocol.KnowledgeQualifyRequest{
		Scope: revisionScope, Key: "initial-review", ProposalID: first.id, SourceSnapshot: first.snapshot,
		Decision: "accept", Rationale: "Mira-Orchid observed the missing customer file.", ReviewAttribution: localReview,
	})...).ID

	public := protocol.PublicKnowledgeFields{
		KnowledgeKind: "warning", Statement: "Check that a relocated package can open its external resource.",
		AppliesWhen:        protocol.Condition{Field: "build.linkage", Op: "eq", Value: "dynamic-native"},
		ExcludedWhen:       []protocol.Condition{{Field: "deployment.mode", Op: "eq", Value: "embedded"}},
		VerificationRecipe: []string{"Move the package outside the build directory.", "Open its external resource."},
		ApprovedSource:     "Release packaging guide, section 4", Review: protocol.ReviewAttribution{Reviewer: "Release board", PolicyVersion: "release-v1", ReviewedAt: revisionTime},
	}
	preview := func(project, name string, req protocol.KnowledgePublicationPreviewRequest) invocation {
		return c.run("knowledge", "preview-publication", "--project", project, "--request", saveLearningRequest(c.db+"-"+name+".json", req))
	}
	publish := func(name string, req protocol.KnowledgePublishRequest) []string {
		return append(t.command("knowledge", "publish", name, req), "--approve")
	}
	req := protocol.KnowledgePublishRequest{Scope: revisionScope, Key: "public-release", KnowledgeID: family, ExpectedRevision: 1, PublicFields: public}
	firstPreview := decode[protocol.KnowledgePublicationPreviewResult](preview("A", "first-preview", req.PreviewRequest()))
	req.SourceSnapshot = firstPreview.SourceSnapshot
	expectError(c.run(publish("local-grant-only", req)...), "REVIEW_REQUIRED")
	check(os.WriteFile(filepath.Join(c.db, "publication-policy.json"), []byte(`{"policy_version":"release-v1","grants":[{"scope":"project:A","reviewer":"Release board","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]}]}`), 0600))

	origin := revisePrivatePublication(t, family, localReview)
	expectError(c.run(publish("outdated-preview", req)...), "STALE_REVISION")
	req.ExpectedRevision = 2
	foreign := req.PreviewRequest()
	foreign.Scope = "project:B"
	expectError(preview("B", "foreign-preview", foreign), "NOT_FOUND")
	approved := decode[protocol.KnowledgePublicationPreviewResult](preview("A", "reviewed-preview", req.PreviewRequest()))
	require(approved.KnowledgeID == family && approved.ExpectedRevision == 2 && len(approved.SourceSnapshot) == 64 &&
		reflect.DeepEqual(approved.PublicFields, public), "public preview changed the approved fields: %+v", approved)
	req.SourceSnapshot = approved.SourceSnapshot
	changed := req
	changed.PublicFields.VerificationRecipe = []string{"Run a different check."}
	changedArgs := publish("changed-projection", changed)
	expectError(c.run(changedArgs...), "STALE_SNAPSHOT")
	args := publish("approved-publication", req)
	expectError(c.run(args[:len(args)-1]...), "INVALID_REQUEST")
	// Discard stdout on the first call: the client must recover the public ID
	// using just its saved request and key after the daemon reopens.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	initial := exec.CommandContext(ctx, c.bin, append([]string{"--json", "--db", c.db}, args...)...)
	initial.Env = append(os.Environ(), c.env...)
	initial.Stderr = os.Stderr
	check(initial.Run())
	shutdown(c)
	published := write(c, args...)
	require(published.Replayed && published.ID != family, "retry failed to recover the new public identity: %+v", published)
	expectError(c.run(changedArgs...), "IDEMPOTENCY_CONFLICT")

	expectError(c.run("knowledge", "read", "--project", "B", "--id", published.ID), "NOT_FOUND")
	expectError(c.run("knowledge", "read", "--project", "B", "--include-global", "--id", family), "NOT_FOUND")
	secrets := append(origin.secrets, family, first.id, first.episode, c.db, "Mira-Orchid", "Orchid", "project:A",
		`"required_support":`, `"evidence_count":`, `"supporting_evidence_ids":`, `"contrary_evidence_ids":`, `"published_from":`)
	observe := func() []json.RawMessage { return publicTargetViews(c, published.ID, approved.PublicFields, secrets) }
	before := observe()
	unchanged := func(stage string) {
		shutdown(c)
		after := observe()
		for i := range before {
			require(bytes.Equal(before[i], after[i]), "%s changed project B's public response %d: %s -> %s", stage, i, before[i], after[i])
		}
	}
	write(c, "invalidate", "--project", "A", "--id", origin.support, "--key", "invalidate-support", "--reason", "Release measured again", "--source", "Mira-Orchid")
	unchanged("private invalidation")
	write(c, "delete", "--project", "A", "--id", origin.support, "--key", "erase-support")
	write(c, "delete", "--project", "A", "--id", origin.contrary, "--key", "erase-counterexample")
	unchanged("private evidence deletion")
	write(c, t.command("knowledge", "delete", "erase-origin", protocol.MemoryWriteRequest{Scope: revisionScope, Key: "erase-origin", ID: family})...)
	unchanged("private family deletion")
	retry := write(c, args...)
	require(retry.Replayed && retry.ID == published.ID, "private deletion changed the public receipt: %+v", retry)
	withdraw := []string{"knowledge", "delete", "--global", "--request", saveLearningRequest(c.db+"-withdraw.json", protocol.MemoryWriteRequest{Scope: "global", Key: "withdraw-public", ID: published.ID})}
	write(c, withdraw...)
	shutdown(c)
	expectError(c.run(args...), "RESOURCE_DELETED")
	expectError(c.run("knowledge", "read", "--project", "B", "--include-global", "--id", published.ID), "NOT_FOUND")
	withdrawn := decode[protocol.TaskAdviceResult](targetPublicationAdvice(c, "dynamic-native", "external", true))
	require(len(withdrawn.Items) == 0 && write(c, withdraw...).Replayed, "withdrawn revision or missing tombstone after restart: %+v", withdrawn)
}

type privatePublication struct {
	support, contrary string
	secrets           []string
}

func revisePrivatePublication(t revisionTrial, family string, reviewer protocol.ReviewAttribution) privatePublication {
	record := func(label string, observed protocol.EvidenceRecordRequest) string {
		return write(t.cli, t.command("evidence", "record", label, observed)...).ID
	}
	missing := checkPackagedResource(t.cli, "Orchid-external", revisionTime, false)
	embedded := t.checkEmbeddedResource("Orchid-contrary")
	support, contrary := record("missing-file", missing), record("embedded-reader", embedded)
	episode := t.episode("Orchid-incident", "Inspect the customer package on the private build machine.", "external", []string{support, contrary})
	base := &protocol.KnowledgeBase{KnowledgeID: family, ExpectedRevision: 1}
	material := t.prepare(episode, base)
	candidate := protocol.LearningSubmitRequest{Key: "private-candidate", ExperienceID: episode, KnowledgeProposal: protocol.KnowledgeProposal{
		Scope: revisionScope, Base: base, KnowledgeKind: "warning", Statement: "Check the external resource in the Orchid release.",
		AppliesWhen: protocol.Condition{Field: "library.name", Op: "eq", Value: "OrchidLoader"}, ExcludedWhen: []protocol.Condition{{Field: "deployment.mode", Op: "eq", Value: "OrchidEmbedded"}},
		SupportingEvidenceIDs: []string{support}, ContraryEvidenceIDs: []string{contrary}, Rationale: "The OrchidEmbedded reader opened its resource without the external file.",
		VerificationRecipe: []string{"Rerun the loader from " + missing.Source}, Limitations: []string{"Examined the Orchid customer deployment."},
		Producer: protocol.Producer{Agent: "Orchid-builder", PromptVersion: "private-1", Source: "Mira-Orchid incident log"}, SourceSnapshot: material.SourceSnapshot,
	}}
	draft := write(t.cli, t.command("learning", "submit", "private-draft", candidate)...).ID
	edited := write(t.cli, t.command("knowledge", "revise", "private-revision", protocol.KnowledgeReviseRequest{
		Scope: revisionScope, Key: "private-revision", KnowledgeID: family, ExpectedRevision: 1, ProposalID: &draft, SourceSnapshot: material.SourceSnapshot, Review: reviewer,
	})...).ID
	return privatePublication{support: support, contrary: contrary, secrets: []string{support, contrary, episode, draft, edited, missing.Source, embedded.Source, material.SourceSnapshot}}
}

func targetPublicationAdvice(c cli, linkage, mode string, includeGlobal bool) invocation {
	facts := protocol.TaskContext{"deployment.mode": mode}
	origins := map[string]protocol.ContextOrigin{"deployment.mode": {Origin: "user_statement", Source: "Target request"}}
	if linkage != "" {
		facts["build.linkage"] = linkage
		origins["build.linkage"] = protocol.ContextOrigin{Origin: "user_statement", Source: "Target request"}
	}
	task := protocol.TaskAdviceRequest{Scope: "project:B", IncludeGlobal: includeGlobal, TaskID: "target-install", Goal: "Relocate the package and open its external resource.", Context: facts, ContextOrigins: origins, MaxItems: 5, MaxContentBytes: 8192}
	return c.run("advise", "--project", "B", "--task", saveLearningRequest(c.db+"-target-intent.json", task))
}

func publicTargetViews(c cli, family string, public protocol.PublicKnowledgeFields, private []string) []json.RawMessage {
	// Compare raw objects so unexpected fields, such as support counts or origin links,
	// cannot disappear silently during typed JSON decoding.
	wire := decode[json.RawMessage](c.run("knowledge", "read", "--project", "B", "--include-global", "--id", family))
	var read map[string]any
	check(json.Unmarshal(wire, &read))
	encoded, err := json.Marshal(public)
	check(err)
	var expected map[string]any
	check(json.Unmarshal(encoded, &expected))
	maps.Copy(expected, map[string]any{"contract_version": float64(1), "kind": "knowledge_revision", "knowledge_id": family, "scope": "global", "revision": float64(1), "lifecycle": "qualified"})
	require(reflect.DeepEqual(read, map[string]any{"revision": expected, "review": expected["review"], "support_status": "current"}), "global fields differ from the approved preview: %s", wire)
	views := []json.RawMessage{wire}
	localOnly := decode[protocol.TaskAdviceResult](targetPublicationAdvice(c, "dynamic-native", "external", false))
	require(len(localOnly.Items) == 0, "global advice appeared in the project-only view: %+v", localOnly)
	for _, scenario := range []struct{ linkage, mode, want, reason string }{
		{"dynamic-native", "external", "recommended", ""}, {"", "external", "conditional", "CONTEXT_MISSING"}, {"dynamic-native", "embedded", "withheld", "CONTEXT_MISMATCH"},
	} {
		data := decode[json.RawMessage](targetPublicationAdvice(c, scenario.linkage, scenario.mode, true))
		views = append(views, data)
		var result protocol.TaskAdviceResult
		check(json.Unmarshal(data, &result))
		require(len(result.Items) == 1 && result.OmittedItems == 0, "unexpected global advice membership: %s", data)
		item := result.Items[0]
		require(item.Scope == "global" && item.KnowledgeID == family && item.Revision == 1 && item.Disposition == scenario.want, "wrong disposition for target facts: %s", data)
		if scenario.want == "recommended" {
			require(item.Statement == public.Statement && item.KnowledgeKind == public.KnowledgeKind && item.ApprovedSource == public.ApprovedSource &&
				reflect.DeepEqual(item.AppliesWhen, public.AppliesWhen) && reflect.DeepEqual(item.ExcludedWhen, public.ExcludedWhen) && slices.Equal(item.VerificationRecipe, public.VerificationRecipe), "wrong target recommendation: %s", data)
		} else {
			require(item.Statement == "" && !strings.Contains(result.Content, public.Statement) && slices.Contains(item.Reasons, scenario.reason), "unsafe or unexplained target advice: %s", data)
			if scenario.want == "conditional" {
				require(slices.Contains(item.MissingFields, "build.linkage") && item.NextCheck != "", "unknown linkage lost the required check: %s", data)
			}
		}
	}
	for _, view := range views {
		for _, secret := range private {
			require(!bytes.Contains(view, []byte(secret)), "target received private value %q: %s", secret, view)
		}
	}
	return views
}

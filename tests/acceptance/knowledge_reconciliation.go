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

func verifyKnowledgeReconciliation(c cli) {
	c.env = append(c.env, "BIGBRAIN_VECTOR_INDEX=off")
	queryIDs(query(c, "--project", "A", "--id", "reconciliation-preflight"))
	defer shutdown(c)
	owner := decode[protocol.StatusResult](c.run("status"))
	require(owner.Capabilities != nil && slices.Contains(owner.Capabilities.Write, "knowledge-reconcile-v1"), "daemon did not advertise revision reconciliation: %+v", owner)
	t := revisionTrial{cli: c, pin: owner.DatabaseID}
	grant := []byte(`{"policy_version":"release-v1","grants":[{"scope":"project:A","reviewer":"release-review","reviewer_origin":"human","knowledge_kinds":["warning"]}]}`)
	for _, policy := range []string{"publication-policy.json", "review-policy.json"} {
		check(os.WriteFile(filepath.Join(c.db, policy), grant, 0600))
	}
	reviewer := protocol.ReviewAttribution{Reviewer: "release-review", PolicyVersion: "release-v1", ReviewedAt: revisionTime}
	qualify := func(draft revisionDraft) string {
		key := "qualify-" + draft.id
		return write(c, t.command("learning", "review", key, protocol.KnowledgeQualifyRequest{Scope: revisionScope, Key: key, ProposalID: draft.id, SourceSnapshot: draft.snapshot,
			Decision: "accept", Rationale: "The relocated package check observed the resource lookup.", ReviewAttribution: reviewer})...).ID
	}
	initial := t.propose("file-loader", "Ship the Linux package resource as a separate file.", nil)
	local := qualify(initial)
	narrow := t.propose("file-layout", "Ship the package resource for Linux readers that use an external file.", &protocol.KnowledgeBase{KnowledgeID: local, ExpectedRevision: 1})
	write(c, t.command("knowledge", "revise", "file-layout-review", protocol.KnowledgeReviseRequest{Scope: revisionScope, Key: "file-layout-review", KnowledgeID: local,
		ExpectedRevision: 1, ProposalID: &narrow.id, SourceSnapshot: narrow.snapshot, Review: reviewer})...)
	other := t.propose("catalog-loader", "Read the package resource from its catalog.", nil)
	origin := qualify(other)
	public := protocol.PublicKnowledgeFields{KnowledgeKind: "warning", Statement: "Ship the package resource catalog for readers that use a catalog.",
		AppliesWhen: protocol.Condition{Field: "library.name", Op: "eq", Value: "catalog"}, ExcludedWhen: []protocol.Condition{},
		VerificationRecipe: []string{"Read the package resource from the installed catalog."}, ApprovedSource: "Public catalog manual", Review: reviewer}
	publish := protocol.KnowledgePublishRequest{Scope: revisionScope, Key: "public-catalog", KnowledgeID: origin, ExpectedRevision: 1, PublicFields: public}
	preview := decode[protocol.KnowledgePublicationPreviewResult](c.run("knowledge", "preview-publication", "--project", "A", "--request", saveLearningRequest(c.db+"-preview.json", publish.PreviewRequest())))
	publish.SourceSnapshot = preview.SourceSnapshot
	global := write(c, append(t.command("knowledge", "publish", "public-catalog", publish), "--approve")...).ID
	write(c, t.command("knowledge", "delete", "remove-local-catalog", protocol.MemoryWriteRequest{Scope: revisionScope, Key: "remove-local-catalog", ID: origin})...)
	pending := t.propose("pending-warning", "Move every package resource to an unreviewed destination.", nil)

	request := protocol.KnowledgeReconcileRequest{Scope: revisionScope, Key: "contexts", IncludeGlobal: true,
		Supporting: protocol.ReconciliationRevision{KnowledgeID: local, Revision: 2}, Contrary: protocol.ReconciliationRevision{KnowledgeID: global, Revision: 1},
		Outcome: "different_contexts", Text: "The release uses file-based and catalog-based package readers.", Author: "local release reviewer", Rationale: "The installed resource checks target different reader conditions.", Source: "Local comparison"}
	stale := request
	stale.Supporting.Revision = 1
	expectError(c.run(t.command("knowledge", "reconcile", "old-head", stale)...), "STALE_REVISION")
	hidden := request
	hidden.IncludeGlobal = false
	expectError(c.run(t.command("knowledge", "reconcile", "hidden-claim", hidden)...), "NOT_FOUND")
	packet := func(project, osName, library string) (protocol.TaskAdviceResult, json.RawMessage) {
		facts := protocol.TaskContext{"deployment.mode": "external", "target.os": osName}
		if library != "" {
			facts["library.name"] = library
		}
		origins := make(map[string]protocol.ContextOrigin, len(facts))
		for field := range facts {
			origins[field] = protocol.ContextOrigin{Origin: "user_statement", Source: "Release target"}
		}
		task := protocol.TaskAdviceRequest{Scope: "project:" + project, IncludeGlobal: true, TaskID: "release", Goal: "Check the package resource after relocation.", Context: facts, ContextOrigins: origins, MaxItems: 5, MaxContentBytes: 8192}
		raw := decode[json.RawMessage](c.run("advise", "--project", project, "--task", saveLearningRequest(c.db+"-intent-"+project+".json", task)))
		var result protocol.TaskAdviceResult
		check(json.Unmarshal(raw, &result))
		require(!strings.Contains(result.Content, pending.statement) && !strings.Contains(result.Content, initial.statement) && !bytes.Contains(raw, []byte(pending.id)), "draft or historical revision reached the target: %s", raw)
		for _, item := range result.Items {
			require(item.KnowledgeID == local && item.Revision == 2 || item.KnowledgeID == global && item.Revision == 1, "unexpected family or ordinal in advice: %+v", item)
		}
		return result, raw
	}
	recommendations := func(project, osName, library string, want ...string) protocol.TaskAdviceResult {
		result, _ := packet(project, osName, library)
		var got []string
		for _, item := range result.Items {
			if item.Disposition == "recommended" {
				got = append(got, item.KnowledgeID)
			} else {
				require(item.Statement == "", "unqualified instruction in %s: %+v", item.Disposition, item)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		require(slices.Equal(got, want), "%s, %s/%s: expected recommended %v, got %+v", project, osName, library, want, result)
		return result
	}
	recommendations("A", "linux", "catalog", local, global)
	missing := recommendations("A", "linux", "", local)
	require(slices.ContainsFunc(missing.Items, func(item protocol.AdviceItem) bool {
		return item.KnowledgeID == global && item.Disposition == "conditional" && slices.Contains(item.MissingFields, "library.name")
	}), "missing catalog prerequisite not reported: %+v", missing)
	recommendations("B", "linux", "catalog", global)
	_, before := packet("B", "linux", "catalog")
	for _, trial := range []struct{ key, outcome, side string }{
		{"contexts", "different_contexts", ""}, {"dispute", "disputed", ""}, {"replace-by-file", "supersedes", "supporting"}, {"replace-by-catalog", "supersedes", "contrary"},
	} {
		request.Key, request.Outcome, request.SupersedingSide = trial.key, trial.outcome, trial.side
		args := t.command("knowledge", "reconcile", trial.key, request)
		review := write(c, args...)
		shutdown(c)
		retry := write(c, args...)
		require(!review.Replayed && retry.Replayed && retry.ID == review.ID, "reconciliation receipt lost after restart: %+v", retry)
		changed := request
		changed.Rationale = "A different review under the original key."
		expectError(c.run(t.command("knowledge", "reconcile", "changed-"+trial.key, changed)...), "IDEMPOTENCY_CONFLICT")
		if trial.outcome == "different_contexts" {
			recommendations("A", "linux", "file", local)
			recommendations("A", "macos", "catalog", global)
			recommendations("A", "linux", "") // The other reader may apply.
		}
		var want []string
		switch trial.side {
		case "supporting":
			want = []string{local}
		case "contrary":
			want = []string{global}
		}
		overlap := recommendations("A", "linux", "catalog", want...)
		if trial.side == "" {
			require(len(overlap.Items) == 2, "overlap lost a visible side: %+v", overlap)
			for _, item := range overlap.Items {
				require(item.Disposition == "withheld" && slices.Contains(item.Reasons, "CONFLICT_UNRESOLVED") && slices.ContainsFunc(item.Conflicts, func(pair protocol.AdviceConflict) bool {
					return pair.ReviewID == review.ID && pair.SupportingID == local && pair.SupportingRevision == 2 && pair.ContraryID == global && pair.ContraryRevision == 1
				}), "withheld overlap lost its reviewed ordinals: %+v", item)
			}
		}
		_, after := packet("B", "linux", "catalog")
		require(bytes.Equal(before, after), "A's %s changed B's public advice: %s -> %s", trial.outcome, before, after)
		expectError(c.run("history", "--project", "B", "--include-global", "--id", review.ID), "NOT_FOUND")
		history := decode[protocol.HistoryResult](c.run("history", "--project", "A", "--include-global", "--id", review.ID))
		r := history.Reconciliation
		require(r != nil && r.Outcome == trial.outcome && r.SupersedingSide == trial.side && r.Supporting != nil && *r.Supporting == request.Supporting && r.Contrary != nil && *r.Contrary == request.Contrary,
			"review history lost the exact pair: %+v", r)
		projectOnly := decode[protocol.HistoryResult](c.run("history", "--project", "A", "--id", review.ID))
		require(projectOnly.Reconciliation != nil && projectOnly.Reconciliation.Supporting == nil && projectOnly.Reconciliation.Contrary == nil,
			"project-only history exposed an incomplete pair: %+v", projectOnly.Reconciliation)
		queryIDs(query(c, "--project", "A", "--id", narrow.id), narrow.id)
		h := decode[protocol.HistoryResult](c.run("history", "--project", "A", "--id", narrow.id))
		require(h.Status == "active" && h.Candidate != nil && h.Candidate.Statement == narrow.statement && len(h.Candidate.SupportingEvidenceIDs) > 0, "review erased the original claim: %+v", h)
		source := h.Candidate.SupportingEvidenceIDs[0]
		queryIDs(query(c, "--project", "A", "--id", source), source)
		h = decode[protocol.HistoryResult](c.run("history", "--project", "A", "--id", source))
		require(h.Status == "active" && h.Memory.Type == "observation", "review changed the original observation: %+v", h)
		pub := decode[protocol.KnowledgeReadResult](c.run("knowledge", "read", "--project", "B", "--include-global", "--id", global))
		require(pub.Revision.Statement == public.Statement && pub.SupportStatus == "current", "private conflict changed public knowledge: %+v", pub)
		write(c, "invalidate", "--id", review.ID, "--project", "A", "--key", "invalidate-"+trial.key, "--reason", "End of this release review", "--source", "Release reviewer")
		recommendations("A", "linux", "catalog", local, global)
		write(c, "delete", "--id", review.ID, "--project", "A", "--key", "erase-"+trial.key)
		expectError(c.run(args...), "RESOURCE_DELETED")
	}
}

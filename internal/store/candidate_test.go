package store

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func candidateForTest(t *testing.T, db *Store, episode string, ids ...string) protocol.LearningSubmitRequest {
	t.Helper()
	bundle, err := db.PrepareLearning(protocol.LearningPrepareRequest{Scope: "project:A", ExperienceID: episode})
	if err != nil {
		t.Fatal(err)
	}
	return protocol.LearningSubmitRequest{Key: "submit-candidate", ExperienceID: episode, KnowledgeProposal: protocol.KnowledgeProposal{
		Scope: "project:A", SourceSnapshot: bundle.SourceSnapshot, KnowledgeKind: "warning", Statement: "Exercise the amethyst loader from a clean installation.",
		AppliesWhen: protocol.Condition{Field: "build.linkage", Op: "eq", Value: "dynamic-native"}, ExcludedWhen: []protocol.Condition{},
		SupportingEvidenceIDs: ids, ContraryEvidenceIDs: []string{}, VerificationRecipe: []string{"Run the relocated binary"},
		Limitations: []string{"Observed on one host"}, Rationale: "The relocated binary saw a different library path",
		Producer: protocol.Producer{Agent: "Review agent", PromptVersion: "v1", Source: "Local installer review"},
	}}
}

func candidateEvidenceForTest(t *testing.T, db *Store, key, origin string) string {
	t.Helper()
	r, err := db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: "project:A", Key: key, Origin: origin, EvidenceGroupID: "packaging", ObservedAt: "2026-11-30T12:00:00Z", Text: key, Source: "Package trial"})
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func requireNoCandidateWrites(t *testing.T, db *Store) {
	t.Helper()
	for _, q := range []string{
		"MATCH (m:Memory {proposal_origin:'structured'}) RETURN count(*);",
		"MATCH (:Memory {proposal_origin:'structured'})-[e:Evidence]->(:Memory) RETURN count(*);",
		"MATCH (r:Receipt {operation:'learning-submit-v1'}) RETURN count(*);",
	} {
		requireSpikeRows(t, db, q, nil, []any{int64(0)})
	}
}

func TestLearningCandidateAdmissionAndReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admission.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	observed := candidateEvidenceForTest(t, db, "isolated-run", "tool_result")
	legacy := recordForTest(t, db, protocol.RecordRequest{Scope: "project:A", Key: "legacy", Text: "Old installation failed", Source: "Historical notebook"}).ID
	contrary := candidateEvidenceForTest(t, db, "another installation worked", "user_statement")
	episode, err := db.StartExperience(experienceFixture(observed, legacy, contrary))
	if err != nil {
		t.Fatal(err)
	}
	r := candidateForTest(t, db, episode.ID, observed, legacy)
	r.ContraryEvidenceIDs = []string{contrary}
	lookup := protocol.QueryRequest{Scope: r.Scope, Mode: "text", Text: "amethyst"}
	if got := queryForTest(t, db, lookup); got.Count != 0 {
		t.Fatalf("unexpected initial search result: %+v", got)
	}
	created, err := db.SubmitLearning(r)
	if err != nil || created.ID == "" || created.Replayed {
		t.Fatalf("submission: %+v, %v", created, err)
	}
	if got := queryForTest(t, db, lookup); got.Count != 1 || got.Matches[0].ID != created.ID || got.Matches[0].Type != "lesson_proposal" {
		t.Fatalf("indexed proposal: %+v", got)
	}
	h := historyForTest(t, db, r.Scope, created.ID)
	if h.Proposal == nil || h.Proposal.Origin != "structured" || h.Proposal.Producer != r.Producer.Agent || h.Memory.Source != r.Producer.Source ||
		h.Proposal.Rationale != r.Rationale || h.Candidate == nil || h.Candidate.Lifecycle != "candidate" || h.Candidate.RequiredSupportCount != 2 || h.Candidate.RequiredContraryCount != 1 {
		t.Fatalf("proposal metadata: %+v", h)
	}
	for _, query := range []string{"MATCH (:LearningHead) RETURN count(*);", "MATCH (:LearningRevision) RETURN count(*);"} {
		requireSpikeRows(t, db, query, nil, []any{int64(0)})
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	slices.Reverse(r.SupportingEvidenceIDs)
	if got, err := db.SubmitLearning(r); err != nil || got != (protocol.WriteResult{ID: created.ID, Replayed: true}) {
		t.Fatalf("canonical replay: %+v, %v", got, err)
	}
	r.Statement = "Retry the amethyst loader with its recorded library."
	_, err = db.SubmitLearning(r)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	r.Key = "different-intent"
	_, err = db.SubmitLearning(r)
	requireCode(t, err, "STALE_SNAPSHOT")
	refresh := candidateForTest(t, db, episode.ID, r.SupportingEvidenceIDs...)
	if refresh.SourceSnapshot == r.SourceSnapshot {
		t.Fatal("new proposal was absent from refreshed material")
	}
	r.SourceSnapshot = refresh.SourceSnapshot
	next, err := db.SubmitLearning(r)
	if err != nil || next.Replayed || next.ID == "" || next.ID == created.ID {
		t.Fatalf("new proposal: %+v, %v", next, err)
	}
	if before := historyForTest(t, db, r.Scope, created.ID); before.Memory.Text != h.Memory.Text || historyForTest(t, db, r.Scope, next.ID).Memory.Text != r.Statement {
		t.Fatal("fresh intent overwrote previous history")
	}
}

func TestLearningCandidateRejectsUnavailableAndUnrelatedSources(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "guards.lbug"), raceSafeMaxDBSize)
	observed := candidateEvidenceForTest(t, db, "source report", "tool_result")
	summary := candidateEvidenceForTest(t, db, "draft", "agent_summary")
	extra := candidateEvidenceForTest(t, db, "separate incident", "user_statement")
	foreign := recordForTest(t, db, protocol.RecordRequest{Scope: "project:B", Key: "foreign", Text: "Other project", Source: "Private"}).ID
	native := consolidateForTest(t, db, protocol.ConsolidateRequest{Key: "extractive", Scope: "project:A", EvidenceIDs: []string{observed}})
	episode, err := db.StartExperience(experienceFixture(observed, summary))
	if err != nil {
		t.Fatal(err)
	}
	valid := candidateForTest(t, db, episode.ID, observed)
	for _, tc := range []struct {
		name, code string
		change     func(*protocol.LearningSubmitRequest)
	}{
		{"fabricated", "NOT_FOUND", func(r *protocol.LearningSubmitRequest) { r.SupportingEvidenceIDs = []string{"no-such-source"} }},
		{"hidden contrary", "NOT_FOUND", func(r *protocol.LearningSubmitRequest) { r.ContraryEvidenceIDs = []string{foreign} }},
		{"omitted contrary", "INVALID_REQUEST", func(r *protocol.LearningSubmitRequest) { r.ContraryEvidenceIDs = []string{extra} }},
		{"omitted support", "INVALID_REQUEST", func(r *protocol.LearningSubmitRequest) { r.SupportingEvidenceIDs = []string{extra} }},
		{"derived proposal", "INVALID_REQUEST", func(r *protocol.LearningSubmitRequest) { r.SupportingEvidenceIDs = []string{native.ID} }},
		{"only agent summary", "INVALID_REQUEST", func(r *protocol.LearningSubmitRequest) { r.SupportingEvidenceIDs = []string{summary} }},
		{"duplicate support", "INVALID_REQUEST", func(r *protocol.LearningSubmitRequest) { r.SupportingEvidenceIDs = []string{observed, observed} }},
		{"invalid condition", "INVALID_REQUEST", func(r *protocol.LearningSubmitRequest) { r.AppliesWhen.Op = "eval" }},
		{"stale snapshot", "STALE_SNAPSHOT", func(r *protocol.LearningSubmitRequest) { r.SourceSnapshot = strings.Repeat("0", 64) }},
		{"missing episode", "NOT_FOUND", func(r *protocol.LearningSubmitRequest) { r.ExperienceID = "no-such-episode" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := valid
			tc.change(&r)
			_, err := db.SubmitLearning(r)
			requireCode(t, err, tc.code)
			requireNoCandidateWrites(t, db)
		})
	}

	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Key: "invalidate", Scope: valid.Scope, ID: observed}, Reason: "Correction", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	_, err = db.SubmitLearning(valid)
	requireCode(t, err, "STALE_SNAPSHOT")
	updated := candidateForTest(t, db, episode.ID, observed)
	_, err = db.SubmitLearning(updated)
	requireCode(t, err, "STALE_SNAPSHOT")
	if _, err := db.Delete(protocol.MemoryWriteRequest{Key: "forget", Scope: valid.Scope, ID: observed}); err != nil {
		t.Fatal(err)
	}
	_, err = db.SubmitLearning(updated)
	requireCode(t, err, "NOT_FOUND")
	requireNoCandidateWrites(t, db)
}

func TestLearningCandidateBoundedMaterialAndHead(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "heads.lbug"), raceSafeMaxDBSize)
	source := candidateEvidenceForTest(t, db, "trial", "tool_result")
	episode, err := db.StartExperience(experienceFixture(source))
	if err != nil {
		t.Fatal(err)
	}
	r := candidateForTest(t, db, episode.ID, source)
	spikeQuery(t, db, "CREATE (:LearningHead {knowledge_id:'family',scope:'project:A',revision:1});", nil)
	spikeQuery(t, db, "MATCH (e:Memory {id:$source}) CREATE (v:LearningRevision {id:'v1',knowledge_id:'family',revision:1,scope:'project:A',lifecycle:'qualified',payload:'{}',required_support:1}) CREATE (v)-[:LearningSupport {scope:'project:A'}]->(e);", map[string]any{"source": source})
	r.Base = &protocol.KnowledgeBase{KnowledgeID: "family", ExpectedRevision: 1}
	p, err := db.PrepareLearning(protocol.LearningPrepareRequest{Scope: r.Scope, ExperienceID: episode.ID, Base: r.Base})
	if err != nil {
		t.Fatal(err)
	}
	r.SourceSnapshot = p.SourceSnapshot
	spikeQuery(t, db, "MATCH (h:LearningHead {knowledge_id:'family'}) SET h.revision=2;", nil)
	_, err = db.SubmitLearning(r)
	requireCode(t, err, "STALE_REVISION")
	r.Base.KnowledgeID = "absent"
	_, err = db.SubmitLearning(r)
	requireCode(t, err, "NOT_FOUND")
	requireNoCandidateWrites(t, db)

	var sources []string
	for _, key := range []string{"long-a", "long-b", "long-c"} {
		src := recordForTest(t, db, protocol.RecordRequest{Scope: r.Scope, Key: key, Text: strings.Repeat("&", protocol.MaxMemoryTextBytes), Source: "Long report"})
		sources = append(sources, src.ID)
	}
	e := experienceFixture(sources...)
	e.Key = "large-experience"
	large, err := db.StartExperience(e)
	if err != nil {
		t.Fatal(err)
	}
	b, err := db.PrepareLearning(protocol.LearningPrepareRequest{Scope: r.Scope, ExperienceID: large.ID})
	if err != nil || !b.Truncated {
		t.Fatalf("expected partial inputs, got truncated=%t, %v", b.Truncated, err)
	}
	r.Base = nil
	r.ExperienceID, r.SourceSnapshot = large.ID, b.SourceSnapshot
	r.SupportingEvidenceIDs = sources[:1]
	_, err = db.SubmitLearning(r)
	requireCode(t, err, "STALE_SNAPSHOT")
	requireNoCandidateWrites(t, db)
}

func TestLearningCandidateRejectsEarlierEpisodeAnchorAsEvidence(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "anchor.lbug"), raceSafeMaxDBSize)
	intent, err := db.StartExperience(experienceFixture())
	if err != nil {
		t.Fatal(err)
	}
	another := experienceFixture()
	another.Key = "new-episode"
	another.TaskID = "new-task"
	episode, err := db.StartExperience(another)
	if err != nil {
		t.Fatal(err)
	}
	// A previously accepted reference can point at a task goal with no
	// observations. Retain it in history without admitting it as a source.
	spikeQuery(t, db, "MATCH (e:LearningExperience {id:$episode}) SET e.evidence_ids=[$intent];", map[string]any{"episode": episode.ID, "intent": intent.ID})
	records, partial, err := db.bundleEvidence(another.Scope, []string{intent.ID})
	if err != nil || partial || len(records) != 1 {
		t.Fatalf("missing legacy episode reference: %d records, partial=%v, err=%v", len(records), partial, err)
	}
	var ref struct{ ID, Kind string }
	if err := json.Unmarshal(records[0], &ref); err != nil || ref.ID != intent.ID || ref.Kind != "experience_reference" {
		t.Fatalf("incorrect legacy episode reference: %s, %v", records[0], err)
	}
	r := candidateForTest(t, db, episode.ID, intent.ID)
	_, err = db.SubmitLearning(r)
	requireCode(t, err, "INVALID_REQUEST")
	requireNoCandidateWrites(t, db)
}

func TestLearningCandidateAtomicRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollback.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	source := candidateEvidenceForTest(t, db, "trial", "tool_result")
	contrary := candidateEvidenceForTest(t, db, "prior pass", "user_statement")
	episode, err := db.StartExperience(experienceFixture(source, contrary))
	if err != nil {
		t.Fatal(err)
	}
	r := candidateForTest(t, db, episode.ID, source)
	r.ContraryEvidenceIDs = []string{contrary}
	db.BeforeCommit = func() { panic("candidate precommit") }
	func() {
		defer func() {
			if got := recover(); got != "candidate precommit" {
				t.Fatalf("did not reach precommit: %v", got)
			}
		}()
		_, _ = db.SubmitLearning(r)
	}()
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	requireNoCandidateWrites(t, db)
	requireSpikeRows(t, db, "MATCH ()-[e:Evidence]->() RETURN count(*);", nil, []any{int64(0)})
	if got, err := db.SubmitLearning(r); err != nil || got.ID == "" || got.Replayed {
		t.Fatalf("retry after rollback: %+v, %v", got, err)
	}
	fresh := candidateForTest(t, db, episode.ID, source)
	fresh.Key = "inactive-episode"
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Key: "close", Scope: r.Scope, ID: episode.ID}, Reason: "Wrong package", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	fresh.SourceSnapshot = candidateForTest(t, db, episode.ID, source).SourceSnapshot
	_, err = db.SubmitLearning(fresh)
	requireCode(t, err, "STALE_SNAPSHOT")
	requireSpikeRows(t, db, "MATCH (r:Receipt {key:'inactive-episode'}) RETURN count(*);", nil, []any{int64(0)})
}

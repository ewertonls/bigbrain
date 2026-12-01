package store

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestCandidateHistoryAndSourceDeletion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "candidate.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	const scope = "project:A"
	record := func(key string) string {
		return recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: key, Text: key, Source: "Experiment logs"}).ID
	}
	support, contrary := record("Supported trial"), record("Contrary trial")
	episode, err := db.StartExperience(experienceFixture(support, contrary))
	if err != nil {
		t.Fatal(err)
	}
	prepare := protocol.LearningPrepareRequest{Scope: scope, ExperienceID: episode.ID}
	bundle, err := db.PrepareLearning(prepare)
	if err != nil {
		t.Fatal(err)
	}
	r := protocol.LearningSubmitRequest{ExperienceID: episode.ID, Key: "draft", KnowledgeProposal: protocol.KnowledgeProposal{
		Scope: scope, KnowledgeKind: "warning", Statement: "Test the relocated package", SourceSnapshot: bundle.SourceSnapshot,
		AppliesWhen: protocol.Condition{Field: "language", Op: "eq", Value: "go"}, ExcludedWhen: []protocol.Condition{},
		VerificationRecipe: []string{"Run from an empty directory"}, SupportingEvidenceIDs: []string{support}, ContraryEvidenceIDs: []string{contrary},
		Rationale: "The path influenced the execution", Limitations: []string{"Only tested on one host"}, Producer: protocol.Producer{Agent: "Reviewer", PromptVersion: "v1", Source: "Trial report"},
	}}
	created, err := db.SubmitLearning(r)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	history := historyForTest(t, db, scope, created.ID)
	c := history.Candidate
	if c == nil || c.ExperienceID == nil || *c.ExperienceID != episode.ID || c.Lifecycle != "candidate" || c.Status != "active" ||
		c.RequiredSupportCount != 1 || c.RequiredContraryCount != 1 || !reflect.DeepEqual(c.KnowledgeProposalRecord, r.Record(created.ID)) {
		t.Fatalf("structured history after restart: %+v", c)
	}
	_, err = db.History(protocol.HistoryRequest{Scope: "project:B", ID: created.ID, IncludeGlobal: true})
	requireCode(t, err, "NOT_FOUND")
	// A bundle selecting only the contrary source still sees the actual typed
	// candidate and obtains its other local citation from the scoped graph.
	related := relatedForTest(t, db, scope, []string{contrary}, nil)
	if len(related) != 2 || related[created.ID]["kind"] != "knowledge_proposal" || related[support]["kind"] != "evidence" ||
		related[created.ID]["applies_when"].(map[string]any)["field"] != "language" {
		t.Fatalf("candidate not projected from contrary citation: %+v", related)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, Key: "forget-source", ID: support}); err != nil {
		t.Fatal(err)
	}
	c = historyForTest(t, db, scope, created.ID).Candidate
	if len(c.SupportingEvidenceIDs) != 0 || c.SupportingEvidenceIDs == nil || !slices.Equal(c.ContraryEvidenceIDs, []string{contrary}) || c.RequiredSupportCount != 1 {
		t.Fatalf("source deletion rewrote original support or left a dangling citation: %+v", c)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, Key: "forget-episode", ID: episode.ID}); err != nil {
		t.Fatal(err)
	}
	c = historyForTest(t, db, scope, created.ID).Candidate
	if c.ExperienceID != nil || c.Statement != r.Statement || c.SourceSnapshot != r.SourceSnapshot || c.RequiredContraryCount != 1 {
		t.Fatalf("episode deletion left an anchor or erased the independent draft: %+v", c)
	}
	requireSpikeRows(t, db, "MATCH (m:Memory {id:$id}) RETURN m.candidate_experience_id;", map[string]any{"id": created.ID}, []any{nil})
	if got, err := db.SubmitLearning(r); err != nil || !got.Replayed || got.ID != created.ID {
		t.Fatalf("original creation replay after deletion of a source: %+v %v", got, err)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, Key: "forget-draft", ID: created.ID}); err != nil {
		t.Fatal(err)
	}
	_, err = db.SubmitLearning(r)
	requireCode(t, err, "RESOURCE_DELETED")
	r.Statement = "Different intent"
	_, err = db.SubmitLearning(r)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
}

func TestCandidateMigrationV9Receipts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v9.lbug")
	db := openLearningSpikeDB(t, path)
	createLearningSpikeV8(t, db)
	for _, statement := range migrations[8] {
		spikeQuery(t, db, statement, nil)
	}
	spikeQuery(t, db, "MATCH (s:BigBrainSchema) SET s.version='9';", nil)
	const scope = "project:A"
	ev := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "trial", Text: "Local installation failed", Source: "Fixture"})
	episode := experienceFixture(ev.ID)
	storedEpisode, err := db.StartExperience(episode)
	if err != nil {
		t.Fatal(err)
	}
	native := protocol.ConsolidateRequest{Scope: scope, Key: "native", EvidenceIDs: []string{ev.ID}}
	external := protocol.ConsolidateRequest{Scope: scope, Key: "draft", EvidenceIDs: []string{ev.ID}, ExternalProposal: &protocol.ExternalProposal{Text: "Repeat the installation", AppliesWhen: "Local", Rationale: "Observed failure", Producer: "Reviewer"}}
	var before []protocol.HistoryResult
	for _, req := range []protocol.ConsolidateRequest{native, external} {
		written := consolidateForTest(t, db, req)
		before = append(before, historyForTest(t, db, scope, written.ID))
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	for i, req := range []protocol.ConsolidateRequest{native, external} {
		got := consolidateForTest(t, db, req)
		now := historyForTest(t, db, scope, got.ID)
		if !got.Replayed || got.ID != before[i].Memory.ID || now.Candidate != nil || !reflect.DeepEqual(now, before[i]) {
			t.Fatalf("legacy history or receipt changed: %+v %+v", got, now)
		}
		encoded, err := json.Marshal(now)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(encoded, &fields); err != nil || fields["candidate"] != nil {
			t.Fatal("legacy history serialized a candidate")
		}
	}
	if got, err := db.StartExperience(episode); err != nil || !got.Replayed || got.ID != storedEpisode.ID {
		t.Fatalf("v9 experience receipt did not replay: %+v %v", got, err)
	}
	requireSpikeRows(t, db, "MATCH (m:Memory) WHERE m.candidate_payload IS NOT NULL OR m.candidate_support_count IS NOT NULL OR m.candidate_contrary_count IS NOT NULL OR m.candidate_experience_id IS NOT NULL RETURN m.id;", nil)
}

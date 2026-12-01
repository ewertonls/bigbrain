package store

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func relatedForTest(t *testing.T, db *Store, scope string, sources []string, base *protocol.KnowledgeBase) map[string]map[string]any {
	t.Helper()
	rows, partial, err := db.relatedBundleRecords(scope, sources, base, bundleSelection{})
	if err != nil || partial {
		t.Fatalf("reading related knowledge returned partial=%v, err=%v", partial, err)
	}
	records := map[string]map[string]any{}
	for _, raw := range rows {
		var r map[string]any
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		id, ok := r["id"].(string)
		if !ok || r["scope"] != scope || records[id] != nil {
			t.Fatalf("invalid or duplicate related record: %s", raw)
		}
		records[id] = r
	}
	return records
}

func TestRelatedBundleLegacyReview(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "review.lbug"), raceSafeMaxDBSize)
	const scope = "project:A"
	record := func(scope, text string) string {
		return recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: text, Text: text, Source: "Lab " + text}).ID
	}
	original := record(scope, "Initial report")
	counter := record(scope, "Counterexample on a clean host")
	coSource := record(scope, "Independent supporting run")
	proposal := consolidateForTest(t, db, protocol.ConsolidateRequest{Scope: scope, Key: "draft", EvidenceIDs: []string{original, coSource},
		ExternalProposal: &protocol.ExternalProposal{Text: "Copy the dependency", AppliesWhen: "Install", Rationale: "Trial", Producer: "Editor"}})
	req := protocol.ReconcileRequest{Scope: scope, Key: "review", SupportingID: proposal.ID, ContraryID: counter,
		Outcome: "disputed", Text: "The environments disagree", AppliesWhen: "Clean host", Rationale: "Different loaders", Author: "Reviewer", Source: "Local review"}
	review, err := db.Reconcile(req)
	if err != nil {
		t.Fatal(err)
	}
	// A local review of a global source is visible, but only its local claim
	// belongs to this projection.
	global := record("global", "Global source details")
	req.Key, req.SupportingID, req.ContraryID, req.IncludeGlobal = "shared-review", global, original, true
	shared, err := db.Reconcile(req)
	if err != nil {
		t.Fatal(err)
	}
	foreign := record("project:B", "Private other-project report")
	req.Scope, req.Key, req.ContraryID = "project:B", "private-review", foreign
	if _, err := db.Reconcile(req); err != nil {
		t.Fatal(err)
	}
	read := func() map[string]map[string]any {
		return relatedForTest(t, db, scope, []string{original}, nil)
	}
	got := read()
	if len(got) != 5 || got[proposal.ID]["producer"] != "Editor" || got[proposal.ID]["kind"] != "legacy_proposal" ||
		got[review.ID]["outcome"] != "disputed" || got[counter]["text"] != "Counterexample on a clean host" ||
		got[coSource]["source"] != "Lab Independent supporting run" || got[shared.ID]["supporting_claim"] != nil {
		t.Fatalf("incorrect related material: %+v", got)
	}
	data, err := json.Marshal(got)
	if err != nil || bytes.Contains(data, []byte(foreign)) || bytes.Contains(data, []byte(global)) {
		t.Fatalf("inaccessible source leaked: %s, %v", data, err)
	}
	spikeQuery(t, db, "MATCH (p:Memory {id:$id})-[edge:Evidence]->(m:Memory) SET edge.activation_count=12;", map[string]any{"id": proposal.ID})
	unrelated := record(scope, "Unrelated local event")
	consolidateForTest(t, db, protocol.ConsolidateRequest{Scope: scope, Key: "unrelated", EvidenceIDs: []string{unrelated}})
	if !reflect.DeepEqual(got, read()) {
		t.Fatal("unrelated proposal or feedback changed related knowledge")
	}
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, Key: "retract", ID: counter}, Reason: "Wrong artifact", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after[counter]["status"] != "invalidated" || after[review.ID]["contrary_claim"].(map[string]any)["status"] != "invalidated" {
		t.Fatal("reconciliation retained outdated contrary evidence")
	}
	// A damaged legacy review with a third endpoint has no identifiable
	// authoritative pair. The partial snapshot cannot select a winning claim.
	spikeQuery(t, db, `MATCH (r:Memory {id:$review}), (e:Memory {id:$id})
CREATE (r)-[:Evidence {scope:$scope,kind:'contrary_claim'}]->(e);`, map[string]any{"review": review.ID, "scope": scope, "id": original})
	rows, partial, err := db.relatedBundleRecords(scope, []string{original}, nil, bundleSelection{})
	if err != nil || !partial {
		t.Fatalf("ambiguous review reported partial=%v, err=%v", partial, err)
	}
	for _, raw := range rows {
		var r map[string]any
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		if r["id"] == review.ID && (r["supporting_claim"] != nil || r["contrary_claim"] != nil) {
			t.Fatal("ambiguous review selected a unique pair")
		}
	}
}

func TestRelatedBundleRevisionBase(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "heads.lbug"), raceSafeMaxDBSize)
	const scope = "project:A"
	source := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "trial", Text: "Measured result", Source: "Fixture"}).ID
	spikeQuery(t, db, "CREATE (:LearningHead {knowledge_id:'family',scope:'project:A',revision:2});", nil)
	for i, id := range []string{"old", "current"} {
		params := map[string]any{"id": id, "revision": int64(i + 1), "source": source, "payload": `{"statement":"Repeat the check"}`}
		spikeQuery(t, db, `MATCH (e:Memory {id:$source}) CREATE (v:LearningRevision {id:$id,knowledge_id:'family',scope:'project:A',revision:$revision,lifecycle:'qualified',payload:$payload,required_support:1,required_contrary:0,required_assessments:0})
CREATE (v)-[:LearningSupport {scope:'project:A'}]->(e);`, params)
	}
	base := &protocol.KnowledgeBase{KnowledgeID: "family", ExpectedRevision: 2}
	got := relatedForTest(t, db, scope, nil, base)
	if len(got) != 2 || got["current"]["support_status"] != "current" || got["current"]["revision"] != float64(2) || got[source]["text"] != "Measured result" {
		t.Fatalf("incorrect base or support: %+v", got)
	}
	for _, requested := range []*protocol.KnowledgeBase{nil, base} {
		discovered := relatedForTest(t, db, scope, []string{source}, requested)
		if len(discovered) != 1 || !reflect.DeepEqual(discovered["current"], got["current"]) {
			t.Fatalf("did not return exactly the effective revision: %+v", discovered)
		}
	}
	_, _, inaccessible := db.relatedBundleRecords("project:B", nil, base, bundleSelection{})
	requireCode(t, inaccessible, "NOT_FOUND")
	_, _, missing := db.relatedBundleRecords(scope, nil, &protocol.KnowledgeBase{KnowledgeID: "missing", ExpectedRevision: 2}, bundleSelection{})
	requireCode(t, missing, "NOT_FOUND")
	if missing.Error() != inaccessible.Error() {
		t.Fatal("base check exposes another project's family")
	}
	_, _, err := db.relatedBundleRecords(scope, nil, &protocol.KnowledgeBase{KnowledgeID: "family", ExpectedRevision: 1}, bundleSelection{})
	requireCode(t, err, "STALE_REVISION")
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, Key: "retract", ID: source}, Reason: "Wrong artifact", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	after := relatedForTest(t, db, scope, nil, base)
	if after["current"]["support_status"] != "stale" || after[source]["status"] != "invalidated" {
		t.Fatalf("base lost live support state: %+v", after)
	}
}

func TestRelatedBundleBoundsProposals(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "bounds.lbug"), raceSafeMaxDBSize)
	const scope = "project:A"
	source := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "trial", Text: "Trial", Source: "Test"}).ID
	for _, key := range []string{"first", "second", "third"} {
		consolidateForTest(t, db, protocol.ConsolidateRequest{Scope: scope, Key: key, EvidenceIDs: []string{source}, ExternalProposal: &protocol.ExternalProposal{
			Text: strings.Repeat("<", protocol.MaxMemoryTextBytes), AppliesWhen: "Install", Rationale: "Trial", Producer: "Editor"}})
	}
	rows, partial, err := db.relatedBundleRecords(scope, []string{source}, nil, bundleSelection{})
	if err != nil || !partial || len(rows) != 2 {
		t.Fatalf("expected two complete proposals, got %d and partial=%v, error=%v", len(rows), partial, err)
	}
	for _, raw := range rows {
		if !json.Valid(raw) {
			t.Fatal("partial proposal record")
		}
	}
}

func TestRevisionReconciliationBindsBothEvidenceSets(t *testing.T) {
	q := newQualificationFixture(t, nil)
	first := acceptConflictFixture(t, q, q.review)
	counter := candidateEvidenceForTest(t, q.db, "Other launch configuration", "tool_result")
	counterexample := candidateEvidenceForTest(t, q.db, "Exception to the second result", "user_statement")
	start := experienceFixture(counter, counterexample)
	start.Key = "other-launch"
	ep, err := q.db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	draft := candidateForTest(t, q.db, ep.ID, counter)
	draft.Key, draft.ContraryEvidenceIDs = "other-candidate", []string{counterexample}
	write, err := q.db.SubmitLearning(draft)
	if err != nil {
		t.Fatal(err)
	}
	secondReview := q.review
	secondReview.Key, secondReview.ProposalID, secondReview.SourceSnapshot = "other-approval", write.ID, draft.SourceSnapshot
	second := acceptConflictFixture(t, q, secondReview)
	base := &protocol.KnowledgeBase{KnowledgeID: first.KnowledgeID, ExpectedRevision: first.Revision}
	read := func() map[string]map[string]any {
		return relatedForTest(t, q.db, q.review.Scope, nil, base)
	}
	before := read()
	req := protocol.KnowledgeReconcileRequest{Scope: q.review.Scope, Key: "compare-launch",
		Supporting: protocol.ReconciliationRevision{KnowledgeID: first.KnowledgeID, Revision: first.Revision},
		Contrary:   protocol.ReconciliationRevision{KnowledgeID: second.KnowledgeID, Revision: second.Revision},
		Outcome:    "supersedes", SupersedingSide: "supporting", Text: "Use the confirmed configuration",
		Rationale: "Compared two reports", Source: "Release review", Author: "Packager"}
	r, err := q.db.ReconcileKnowledge(req)
	if err != nil {
		t.Fatal(err)
	}
	got := read()
	if before[second.KnowledgeID] != nil || got[r.ID]["superseding_side"] != "supporting" ||
		got[second.KnowledgeID]["kind"] != "knowledge_revision" || got[counter]["kind"] != "evidence" ||
		got[counterexample]["kind"] != "evidence" || got[q.contrary]["kind"] != "evidence" {
		t.Fatalf("snapshot missing the opposing material: %+v", got)
	}
	if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: req.Scope, ID: r.ID, Key: "remove-comparison"}); err != nil {
		t.Fatal(err)
	}
	if after := read(); !reflect.DeepEqual(before, after) {
		t.Fatal("an erased reconciliation still influences the snapshot")
	}
}

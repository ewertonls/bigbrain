package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// The producer's private proposal and supporting IDs are separate from the
// fields the reviewer approves for transfer. The store supplies identity,
// scope, lifecycle and revision. Conditions here come from the schema fixtures.
type spikeReviewedFields struct {
	KnowledgeKind      string            `json:"knowledge_kind"`
	Statement          string            `json:"statement"`
	AppliesWhen        json.RawMessage   `json:"applies_when"`
	ExcludedWhen       []json.RawMessage `json:"excluded_when"`
	VerificationRecipe []string          `json:"verification_recipe"`
	ApprovedSource     string            `json:"approved_source,omitempty"`
	Review             struct {
		Reviewer      string `json:"reviewer"`
		PolicyVersion string `json:"policy_version"`
		ReviewedAt    string `json:"reviewed_at"`
	} `json:"review"`
}

// Check the head and scope on the authoritative graph. Compare to the initial
// material support count: DETACH DELETE can remove only one of several edges.
const spikeEligibleRevisions = `
MATCH (h:LearningHead), (r:LearningRevision)
WHERE h.knowledge_id=r.knowledge_id AND h.scope=r.scope AND h.revision=r.revision
  AND (r.scope=$scope OR ($includeGlobal AND r.scope='global')) AND r.lifecycle='qualified'
  AND ($id='' OR r.id=$id)
OPTIONAL MATCH (r)-[s:LearningSupport]->(e:Memory)
WHERE r.scope<>'global' AND s.scope=r.scope AND e.scope=r.scope AND e.status='active'
WITH r, count(DISTINCT e.id) AS live
WHERE (r.scope='global' AND r.required_support=0)
   OR (r.scope=$scope AND r.required_support>0 AND live=r.required_support)
RETURN r.id, r.scope, r.revision, r.payload, live ORDER BY r.id;`

// Project the validated inputs relevant to the storage experiment. Production
// admission, proposal snapshots and policy evaluation have separate task owners.
type spikeQualification struct {
	Fields      spikeReviewedFields `json:"fields"`
	EvidenceIDs []string            `json:"evidence_ids"`
	OriginID    string              `json:"origin_id,omitempty"` // Exact local revision approved for transfer.
}

func spikeQualify(db *Store, project, key string, q spikeQualification) (protocol.WriteResult, error) {
	scope, operation := project, "knowledge-qualify-v1"
	if q.OriginID != "" {
		scope, operation = "global", "knowledge-publish-v1"
	}
	q.EvidenceIDs = append([]string{}, q.EvidenceIDs...)
	slices.Sort(q.EvidenceIDs)
	input := struct {
		Scope string `json:"scope"`
		Key   string `json:"key"`
		spikeQualification
	}{project, key, q}
	body, err := canonicalSpikeJSON(input)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return db.write(operation, project, key, "", body, func(id string) error {
		if q.Fields.Review.Reviewer == "" || q.Fields.Review.PolicyVersion == "" || q.Fields.Review.ReviewedAt == "" {
			return protocol.NewError("INVALID_REQUEST", "A qualification review is required.")
		}
		if scope == "global" {
			if q.Fields.ApprovedSource == "" || len(q.EvidenceIDs) != 0 {
				return protocol.NewError("INVALID_REQUEST", "Transfer requires reviewed public evidence.")
			}
			origin, err := db.query(spikeEligibleRevisions, map[string]any{"scope": project, "id": q.OriginID, "includeGlobal": false})
			if err != nil {
				return err
			}
			if len(origin) != 1 {
				return unavailableEvidence()
			}
		} else if len(q.EvidenceIDs) == 0 {
			return unavailableEvidence()
		}
		payload, err := canonicalSpikeJSON(q.Fields)
		if err != nil {
			return err
		}
		_, err = db.query(`CREATE (:LearningHead {knowledge_id:$id, scope:$scope, revision:1}),
(:LearningRevision {id:$id, knowledge_id:$id, scope:$scope, revision:1,
lifecycle:'qualified', required_support:$n, payload:$payload});`, map[string]any{
			"id": id, "scope": scope, "n": int64(len(q.EvidenceIDs)), "payload": string(payload),
		})
		if err != nil || scope == "global" {
			return err
		}
		rows, err := db.query(originalEvidence+`
WITH DISTINCT e MATCH (r:LearningRevision {id:$id, scope:$scope})
CREATE (r)-[:LearningSupport {scope:$scope}]->(e)
RETURN count(*);`, map[string]any{"ids": q.EvidenceIDs, "scope": scope, "id": id})
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0][0] != int64(len(q.EvidenceIDs)) {
			return unavailableEvidence()
		}
		return nil
	})
}

func readLearningSpikeExamples(t *testing.T, name string) []json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../docs/intelligence/contracts/examples", name))
	if err != nil {
		t.Fatal(err)
	}
	var records []json.RawMessage
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	return records
}

func TestLearningScopeSpike(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scope.lbug")
	db := openLearningSpikeDB(t, path)
	createLearningSpikeV8(t, db)
	installLearningSpikeTables(t, db)

	// Load both episodes' evidence and translate their synthetic names to the
	// opaque IDs returned by the real store. Only the explicitly reviewed
	// subset of the public revision can become a transferable payload.
	ids := map[string]string{}
	var proposal struct {
		spikeReviewedFields
		Scope                 string
		SupportingEvidenceIDs []string `json:"supporting_evidence_ids"`
	}
	var approved spikeReviewedFields
	var reviewedRecord json.RawMessage
	for _, file := range []string{"relocatable-package.json", "application-result.json"} {
		for _, raw := range readLearningSpikeExamples(t, file) {
			var record struct{ Kind, ID, Scope, Text, Source string }
			if err := json.Unmarshal(raw, &record); err != nil {
				t.Fatal(err)
			}
			switch record.Kind {
			case "evidence":
				ids[record.ID] = recordForTest(t, db, protocol.RecordRequest{Scope: record.Scope,
					Key: record.ID, Text: record.Text, Source: record.Source}).ID
			case "knowledge_proposal":
				if err := json.Unmarshal(raw, &proposal); err != nil {
					t.Fatal(err)
				}
			case "knowledge_revision":
				reviewedRecord = raw
				if err := json.Unmarshal(raw, &approved); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	const target = "project:second-package"
	project := proposal.Scope
	if project != "project:packaging-demo" || len(proposal.SupportingEvidenceIDs) != 2 || ids["e-target-check"] == "" {
		t.Fatal("missing source/target fixtures")
	}
	local := proposal.spikeReviewedFields
	local.Review.Reviewer = "origin reviewer"
	local.Review.PolicyVersion = "project-review-v1"
	local.Review.ReviewedAt = "2026-11-02T09:00:00Z"
	qualify := func(aliases []string) (protocol.WriteResult, error) {
		material := make([]string, 0, len(aliases))
		for _, alias := range aliases {
			id, ok := ids[alias]
			if !ok {
				id = alias // Syntactically valid, absent in the database.
			}
			material = append(material, id)
		}
		return spikeQualify(db, project, "local", spikeQualification{Fields: local, EvidenceIDs: material})
	}
	// Identical substitution to the shape-valid wrong-scope example in the
	// schema check. Foreign and absent evidence must produce the same error.
	for _, alias := range []string{"e-target-check", "missing"} {
		_, err := qualify([]string{alias})
		requireCode(t, err, "NOT_FOUND")
		if err.Error() != unavailableEvidence().Error() {
			t.Fatalf("reference lookup exposed its identity: %v", err)
		}
	}
	private, err := qualify(proposal.SupportingEvidenceIDs)
	if err != nil {
		t.Fatal(err)
	}
	reordered := slices.Clone(proposal.SupportingEvidenceIDs)
	slices.Reverse(reordered)
	if got, err := qualify(reordered); err != nil || got != (protocol.WriteResult{ID: private.ID, Replayed: true}) {
		t.Fatalf("replaying reordered material sources = %+v, %v", got, err)
	}
	unreviewed := approved
	unreviewed.Review.Reviewer = ""
	_, err = spikeQualify(db, project, "transfer", spikeQualification{Fields: unreviewed, OriginID: private.ID})
	requireCode(t, err, "INVALID_REQUEST")
	noSource := approved
	noSource.ApprovedSource = ""
	_, err = spikeQualify(db, project, "transfer", spikeQualification{Fields: noSource, OriginID: private.ID})
	requireCode(t, err, "INVALID_REQUEST")
	_, err = spikeQualify(db, target, "transfer", spikeQualification{Fields: approved, OriginID: private.ID})
	requireCode(t, err, "NOT_FOUND")
	transfer := spikeQualification{Fields: approved, OriginID: private.ID}
	public, err := spikeQualify(db, project, "transfer", transfer)
	if err != nil {
		t.Fatal(err)
	}

	selectIn := func(scope string, includeGlobal bool) [][]any {
		t.Helper()
		return spikeQuery(t, db, spikeEligibleRevisions, map[string]any{"scope": scope, "includeGlobal": includeGlobal, "id": ""})
	}
	if rows := selectIn(target, false); len(rows) != 0 {
		t.Fatalf("target without global inclusion saw revisions: %v", rows)
	}
	originRows, before := selectIn(project, true), selectIn(target, true)
	if len(originRows) != 2 || len(before) != 1 || before[0][0] != public.ID || before[0][1] != "global" || before[0][4] != int64(0) {
		t.Fatalf("unexpected eligible revisions: origin=%v, target=%v", originRows, before)
	}
	// Compare the actual stored payload to the independently reviewed fixture
	// minus engine-owned envelope fields, so extra copied fields fail too.
	var expected, actual map[string]any
	if err := json.Unmarshal(reviewedRecord, &expected); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"contract_version", "kind", "knowledge_id", "revision", "scope", "lifecycle"} {
		delete(expected, name)
	}
	if err := json.Unmarshal([]byte(before[0][3].(string)), &actual); err != nil || !reflect.DeepEqual(expected, actual) {
		t.Fatalf("public projection = %v, want exactly %v: %v", actual, expected, err)
	}

	// Construct counts, stable order, explanations (review/public evidence)
	// and a digest only from rows already filtered for visibility and support.
	snapshot := func(rows [][]any) []byte {
		t.Helper()
		b, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	want := snapshot(before)
	originFingerprint, targetFingerprint := sha256.Sum256(snapshot(originRows)), sha256.Sum256(want)
	for _, secret := range []string{project, ids["e-load-failure"], ids["e-load-success"], private.ID, local.Statement, "fixture://packaging-demo/"} {
		if bytes.Contains(want, []byte(secret)) {
			t.Fatalf("private data in public row: %q", secret)
		}
	}
	checkAfter := func() {
		t.Helper()
		remaining := selectIn(project, true)
		if !reflect.DeepEqual(remaining, before) || sha256.Sum256(snapshot(remaining)) == originFingerprint {
			t.Fatalf("local source loss did not retract the dependent revision: %v", remaining)
		}
		got := snapshot(selectIn(target, true))
		if sha256.Sum256(got) != targetFingerprint {
			t.Fatalf("private change altered public selection: %s != %s", got, want)
		}
	}
	// Run the v8 primitive in its original catalog. The current writer also
	// posts notices using the revision dependencies introduced in v16.
	invalidate := protocol.InvalidateRequest{
		MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: project, ID: ids["e-load-failure"], Key: "invalidate-source"},
		Reason:             "Fixture replaced", Source: "Local reviewer",
	}
	_, err = db.write("invalidate", invalidate.Scope, invalidate.Key, invalidate.ID, invalidate, func(string) error {
		return db.invalidateMemory(invalidate)
	})
	if err != nil {
		t.Fatal(err)
	}
	checkAfter()
	// Exercise the v8 delete primitive in its original v8 catalog. The
	// production delete also detaches references from v9 learning episodes.
	remove := protocol.MemoryWriteRequest{Scope: project, ID: ids["e-load-failure"], Key: "delete-source"}
	if _, err := db.write("delete", remove.Scope, remove.Key, remove.ID, remove, func(id string) error {
		return db.deleteMemory(remove.Scope, id)
	}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = openLearningSpikeDB(t, path)
	checkAfter()
	// A delayed delivery recovers the already-reviewed public result even
	// though the current private revision would no longer qualify for transfer.
	replay, err := spikeQualify(db, project, "transfer", transfer)
	if err != nil || replay != (protocol.WriteResult{ID: public.ID, Replayed: true}) {
		t.Fatalf("transfer replay after private source deletion = %+v, %v", replay, err)
	}
	// Explicit deletion of the public copy tombstones its origin-scoped
	// receipt. This is a separate write from deleting the source evidence.
	if _, err := deleteSpikeKnowledge(db, protocol.MemoryWriteRequest{Scope: "global", ID: public.ID, Key: "delete-public"}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = openLearningSpikeDB(t, path)
	_, err = spikeQualify(db, project, "transfer", transfer)
	requireCode(t, err, "RESOURCE_DELETED")
	if rows := selectIn(target, true); len(rows) != 0 {
		t.Fatalf("public deletion left eligible rows: %v", rows)
	}
}

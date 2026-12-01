package store

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
	bolt "go.etcd.io/bbolt"
)

func TestKnowledgeVectorFollowsReviewedHeadAndRestore(t *testing.T) {
	q, change := pendingRevision(t)
	words := filepath.Join(t.TempDir(), "encoder")
	replaceWords(t, words, "4 2\nprobeone 1 0\nprobetwo 0 1\namethyst 1 0\nremaining 0 1\n")
	t.Setenv("BIGBRAIN_EMBEDDINGS", words)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".9")
	check := func(goal string, ordinal int64) {
		t.Helper()
		r := adviceRequest(goal)
		r.Context = protocol.TaskContext{"target.os": "darwin", "build.linkage": "dynamic-native"}
		r.ContextOrigins["build.linkage"] = protocol.ContextOrigin{Origin: "tool_result", Source: "Binary inspection"}
		got, err := q.db.TaskAdvice(r)
		if err != nil {
			t.Fatal(err)
		}
		if ordinal == 0 && len(got.Items) == 0 {
			return
		}
		if len(got.Items) != 1 || got.Items[0].KnowledgeID != change.KnowledgeID || got.Items[0].Revision != ordinal || got.Items[0].Disposition != "recommended" {
			t.Fatalf("%q returned %+v, want current revision %d", goal, got, ordinal)
		}
	}
	check("probeone", 1)
	check("probetwo", 0)
	if _, err := q.db.ReviseKnowledge(change); err != nil {
		t.Fatal(err)
	}
	check("probeone", 0)
	check("probetwo", 2)
	restore := restoreRequest(t, q, change.KnowledgeID, 2, 1, "restore-statement")
	if _, err := q.db.ReviseKnowledge(restore); err != nil {
		t.Fatal(err)
	}
	check("probetwo", 0)
	check("probeone", 3)
}

func TestKnowledgeVectorCacheTracksCurrentScopedStatements(t *testing.T) {
	q := newQualificationFixture(t, nil)
	db := q.db
	words := filepath.Join(t.TempDir(), "encoder")
	t.Setenv("BIGBRAIN_EMBEDDINGS", words)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".7")
	replaceWords(t, words, northWords)
	linux := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	const a, b = "project:A", "project:B"
	localID := q.source // Memory and Knowledge may legitimately share an opaque ID.
	putAdviceFixture(t, db, a, localID, "north local", linux, q.source)
	putAdviceFixture(t, db, "global", "public", "north public", linux, "")
	foreign := recordForTest(t, db, protocol.RecordRequest{Scope: b, Key: "b-source", Text: "Independent report", Source: "B trial"})
	putAdviceFixture(t, db, b, "foreign", "south foreign", linux, foreign.ID)
	// Count actual encoder invocations, including attempts to encode a warm
	// zero-result vector. The goal is expected once on every request.
	read := func(scope string, encoded ...string) protocol.TaskAdviceResult {
		t.Helper()
		r := adviceRequest("lookup")
		r.Scope, r.IncludeGlobal = scope, true
		model, _, _ := db.vectorModel(scope)
		if model == nil {
			t.Fatal("expected a local encoder")
		}
		original := model.encode
		defer func() { model.encode = original }()
		var got []string
		model.encode = func(text string) []float32 {
			got = append(got, text)
			return original(text)
		}
		result, err := db.TaskAdvice(r)
		slices.Sort(got)
		want := append(encoded, r.Goal)
		slices.Sort(want)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%s encoded %v, want %v: %v", scope, got, want, err)
		}
		return result
	}
	txID := func() int {
		t.Helper()
		if err := db.openVectorCache(); err != nil {
			t.Fatal(err)
		}
		var id int
		if err := db.cache.View(func(tx *bolt.Tx) error { id = tx.ID(); return nil }); err != nil {
			t.Fatal(err)
		}
		return id
	}
	packet := func(r protocol.TaskAdviceResult) []byte {
		t.Helper()
		out, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := txID()
	firstA := read(a, "north local", "north public")
	if len(firstA.Items) != 2 || txID() != before+1 {
		t.Fatal("cold page must populate both visible scopes in one transaction")
	}
	if got := read(b, "south foreign"); len(got.Items) != 1 || got.Items[0].KnowledgeID != "public" {
		t.Fatalf("north B packet: %+v", got)
	}
	modelA := db.model
	replaceWords(t, words, southWords)
	if got := read(a, "north local", "north public"); len(got.Items) != 0 {
		t.Fatalf("mixed coordinates after switching model: %+v", got)
	}
	beforeB := packet(read(b, "south foreign"))
	modelB := db.model
	if modelA.fingerprint == modelB.fingerprint {
		t.Fatal("fixtures share a fingerprint")
	}
	// A Memory index build sweeps obsolete Memory IDs in the same model.
	// The statement slots must survive, even when a source ID equals a family.
	recordForTest(t, db, protocol.RecordRequest{Scope: a, Key: "south-memory", Text: "south", Source: "Index check"})
	if got := queryForTest(t, db, protocol.QueryRequest{Scope: a, Mode: "hybrid", Text: "lookup", IncludeGlobal: true}); got.Fallback != "" {
		t.Fatalf("Memory index collided with revision slots: %+v", got)
	}
	read(a)
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".9")
	warm := txID()
	read(a)
	if txID() != warm {
		t.Fatal("a warm cutoff change wrote to the cache")
	}
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".7")
	v, err := db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: a, KnowledgeID: localID})
	if err != nil {
		t.Fatal(err)
	}
	update := func() {
		t.Helper()
		raw, err := json.Marshal(v.Revision)
		if err != nil {
			t.Fatal(err)
		}
		spikeQuery(t, db, "MATCH (v:LearningRevision {id:$id}) SET v.payload=$raw;", map[string]any{"id": localID, "raw": string(raw)})
	}
	v.Revision.ApprovedSource = "New attribution for the same statement"
	update()
	read(a)
	v.Revision.Statement = "south local"
	update()
	if got := read(a, "south local"); len(got.Items) != 1 || got.Items[0].KnowledgeID != localID {
		t.Fatalf("new text did not reach south semantic lookup: %+v", got)
	}
	replaceWords(t, words, northWords)
	if got := read(a, "south local"); len(got.Items) != 1 || got.Items[0].KnowledgeID != "public" {
		t.Fatalf("previous text matched in north space: %+v", got)
	}
	replaceWords(t, words, southWords)
	read(a)
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: a, Key: "withdraw-proof", ID: q.source}, Reason: "Wrong artifact", Source: "Maintainer"}); err != nil {
		t.Fatal(err)
	}
	stale := read(a)
	if len(stale.Items) != 1 || stale.Items[0].Disposition != "withheld" || !slices.Contains(stale.Items[0].Reasons, "EVIDENCE_STALE") {
		t.Fatalf("warm vector resurrected stale advice: %+v", stale)
	}
	if !bytes.Equal(beforeB, packet(read(b))) {
		t.Fatal("private invalidation changed B's packet")
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if !bytes.Equal(packet(stale), packet(read(a))) || !bytes.Equal(beforeB, packet(read(b))) {
		t.Fatal("restart changed scoped eligibility or advice bytes")
	}
	// Leave a valid persisted vector in both fingerprints by closing the
	// sidecar before erasure. The graph commit and semantic fallback work.
	if err := db.cache.Close(); err != nil {
		t.Fatal(err)
	}
	erase := protocol.MemoryWriteRequest{Scope: a, ID: localID, Key: "erase-head"}
	if _, err := db.DeleteKnowledge(erase); err != nil {
		t.Fatal(err)
	}
	if got := read(a, "north public"); len(got.Items) != 0 || !bytes.Equal(beforeB, packet(read(b, "north public", "south foreign"))) {
		t.Fatalf("unavailable cache affected scoped advice: %+v", got)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if got := read(a); len(got.Items) != 0 || !bytes.Equal(beforeB, packet(read(b))) {
		t.Fatalf("orphaned vector appeared after restart: %+v", got)
	}
	checkSlots := func(want bool) {
		t.Helper()
		if err := db.cache.View(func(tx *bolt.Tx) error {
			for _, m := range []*encoder{modelA, modelB} {
				rows := vectorsForScope(tx, a).namespace(m).Bucket([]byte(revisionVectorBucket))
				if (rows.Get([]byte(localID)) != nil) != want {
					t.Fatalf("unexpected cached family in %x, want present=%t", m.fingerprint, want)
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	checkSlots(true)
	if got, err := db.DeleteKnowledge(erase); err != nil || !got.Replayed {
		t.Fatalf("delete retry: %+v, %v", got, err)
	}
	checkSlots(false)
}

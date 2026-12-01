package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
	bolt "go.etcd.io/bbolt"
)

func TestDeleteKnowledgeRequiresOwnerAndTombstonesOriginReceipts(t *testing.T) {
	q := newQualificationFixture(t, nil)
	local, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	// The receipt for a public projection belongs to the approving project.
	// Import the minimal physical shape while publication is a separate operation.
	putAdviceFixture(t, q.db, "global", "public", "Inspect the installed package", q.proposal.AppliesWhen, "")
	body := protocol.MemoryWriteRequest{Scope: q.review.Scope, ID: "public", Key: "publish-fixture"}
	raw, err := protocol.CanonicalLearningJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	publish := func() (protocol.WriteResult, error) {
		return q.db.write("knowledge-publish-v1", body.Scope, body.Key, body.ID, raw, func(string) error { return nil })
	}
	if _, err := publish(); err != nil {
		t.Fatal(err)
	}
	erase := protocol.MemoryWriteRequest{Scope: "project:B", Key: "erase-public", ID: "public"}
	_, err = q.db.DeleteKnowledge(erase)
	requireCode(t, err, "NOT_FOUND")
	erase.Scope = "global"
	if _, err = q.db.DeleteKnowledge(erase); err != nil {
		t.Fatal(err)
	}
	_, err = publish()
	requireCode(t, err, "RESOURCE_DELETED")
	altered := erase
	altered.ID = local.ID
	_, err = q.db.DeleteKnowledge(altered)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	if got, err := q.db.QualifyKnowledge(q.review); err != nil || !got.Replayed || got.ID != local.ID {
		t.Fatalf("wrong local receipt: %+v %v", got, err)
	}
}

// Lose the cache cleanup after the graph commit. The next model-backed read
// must intersect the stale on-disk namespace with current graph membership.
func TestLearningDeletionAfterVectorCleanupFailure(t *testing.T) {
	model := filepath.Join(t.TempDir(), "model")
	if err := os.WriteFile(model, []byte("3 2\nheliotrope 1 0\nload 1 0\npackage 0 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIGBRAIN_EMBEDDINGS", model)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "0.9")
	q := newQualificationFixture(t, nil)
	db := q.db
	src := recordForTest(t, db, protocol.RecordRequest{Scope: q.review.Scope, Key: "unique-observation", Text: "Heliotrope", Source: "Private trace"})
	putAdviceFixture(t, db, q.review.Scope, "local", "Check the installed package", protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, src.ID)
	query := protocol.QueryRequest{Scope: q.review.Scope, Text: "load", Mode: "hybrid"}
	if got := queryForTest(t, db, query); len(got.Matches) == 0 || got.Matches[0].ID != src.ID {
		t.Fatalf("vector fixture: %+v", got)
	}
	advice := adviceRequest("installed package")
	read := func(want string) {
		t.Helper()
		res, err := db.TaskAdvice(advice)
		if err != nil || len(res.Items) != 1 || res.Items[0].Disposition != want {
			t.Fatalf("advice: %+v %v", res, err)
		}
	}
	read("recommended")
	if err := db.cache.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{ID: src.ID, Scope: query.Scope, Key: "erase-original"}); err != nil {
		t.Fatal(err)
	}
	read("withheld")
	db.Close()
	db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if err := db.openVectorCache(); err != nil {
		t.Fatal(err)
	}
	enc, _, _ := db.vectorModel(query.Scope)
	err := db.cache.View(func(tx *bolt.Tx) error {
		b := vectorsForScope(tx, query.Scope).namespace(enc)
		if b == nil || b.Get([]byte(src.ID)) == nil {
			t.Fatal("fixture lost stale persisted vector before rebuild")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := queryForTest(t, db, query)
	if slices.ContainsFunc(got.Matches, func(m protocol.Match) bool { return m.ID == src.ID }) {
		t.Fatalf("rebuild resurrected deleted source: %+v", got)
	}
	read("withheld")
}

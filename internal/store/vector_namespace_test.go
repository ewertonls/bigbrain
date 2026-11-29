package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
	bolt "go.etcd.io/bbolt"
)

// Two local word2vec fixtures use the same dimension but different query and
// document coordinates. Cross-encoder results cannot pass the cosine checks.
const (
	northWords = "3 2\nlookup 1 0\nnorth 4 3\nsouth 0 1\n"
	southWords = "3 2\nlookup 0 1\nnorth -1 0\nsouth 3 4\n"
)

func replaceWords(t *testing.T, path, words string) {
	t.Helper()
	if err := os.WriteFile(path+".new", []byte(words), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
}

func TestVectorNamespacesFollowQuerySnapshot(t *testing.T) {
	dir := t.TempDir()
	words := filepath.Join(dir, "local-model")
	replaceWords(t, words, northWords)
	t.Setenv("BIGBRAIN_EMBEDDINGS", words)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".7")
	path := filepath.Join(dir, "memory.lbug")
	s := openTestStore(t, path)
	var globalNorth string
	for _, scope := range []string{"project:A", "project:B", "global"} {
		for _, term := range []string{"north", "south"} {
			r := recordForTest(t, s, protocol.RecordRequest{Scope: scope, Key: scope + term, Text: term, Source: scope + "/" + term})
			if scope == "global" && term == "north" {
				globalNorth = r.ID
			}
		}
	}
	recordForTest(t, s, protocol.RecordRequest{Scope: "global", Key: "empty", Text: "unknown", Source: "empty"})

	var progress func(protocol.IndexProgress)
	check := func(scope string, reads, rebuilt int, writes bool, sources ...string) *encoder {
		t.Helper()
		if err := s.openVectorCache(); err != nil {
			t.Fatal(err)
		}
		before := s.cache.Stats()
		q := protocol.QueryRequest{Scope: scope, Text: "lookup", Mode: "hybrid", IncludeGlobal: true}
		recalculated := 0
		result, err := s.QueryWithProgress(t.Context(), q, func(p protocol.IndexProgress) {
			if p.Phase == "recalculation" && p.Completed == p.Total {
				recalculated += p.Total
			}
			if progress != nil {
				progress(p)
			}
		})
		if err != nil || result.Fallback != "" {
			t.Fatalf("query: %+v, error %v", result, err)
		}
		after := s.cache.Stats()
		readTx := after.TxN - before.TxN
		pageWrites := after.TxStats.GetWrite() - before.TxStats.GetWrite()
		var got []string
		for _, m := range result.Matches {
			if m.Reason.Kind != "vector" || math.Abs(m.Reason.Cosine-.8) > 1e-6 {
				t.Fatalf("mixed or unexpected coordinates: %+v", m)
			}
			got = append(got, m.Source)
		}
		slices.Sort(got)
		slices.Sort(sources)
		if !slices.Equal(got, sources) || result.Count != len(sources) {
			t.Fatalf("sources %v, want %v", got, sources)
		}
		t.Logf("%s: read tx=%d, recalculated=%d, bbolt writes=%d", scope, readTx, recalculated, pageWrites)
		if readTx != reads || recalculated != rebuilt || (pageWrites > 0) != writes {
			t.Fatalf("want %d read transactions, %d recalculated documents, writes=%t", reads, rebuilt, writes)
		}
		if len(s.indexes) != 2 || s.indexes[scope].indexedBy != s.model || s.indexes["global"].indexedBy != s.model {
			t.Fatalf("resident indexes do not share the one active encoder for %s", scope)
		}
		return s.model
	}

	// Replace the file during project indexing, before the included global
	// memories have been indexed. Only the next request may see the new model.
	switched := false
	progress = func(p protocol.IndexProgress) {
		if !switched && p.Scope == "project:A" && p.Phase == "recalculation" {
			replaceWords(t, words, southWords)
			switched = true
		}
	}
	north := check("project:A", 2, 5, true, "project:A/north", "global/north")
	progress = nil
	south := check("project:B", 2, 5, true, "project:B/south", "global/south")
	if !switched || north.dim != south.dim || north.fingerprint == south.fingerprint {
		t.Fatal("expected two different fingerprints of the same dimension")
	}
	replaceWords(t, words, northWords)
	check("project:A", 2, 0, false, "project:A/north", "global/north")
	s.Close()
	s = openTestStore(t, path)
	replaceWords(t, words, southWords)
	check("project:B", 2, 0, false, "project:B/south", "global/south")
	replaceWords(t, words, northWords)
	check("project:A", 2, 0, false, "project:A/north", "global/north")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".9")
	check("project:A", 0, 0, false)
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".7")
	check("project:A", 0, 0, false, "project:A/north", "global/north")

	// Restore changed authoritative text under the same ID. Each retained
	// encoder must notice the content change, including after eviction from RAM.
	if _, err := s.query("MATCH (m:Memory {id:$id}) SET m.text='south';", map[string]any{"id": globalNorth}); err != nil {
		t.Fatal(err)
	}
	delete(s.indexes, "global")
	check("project:A", 1, 1, true, "project:A/north")
	replaceWords(t, words, southWords)
	check("project:B", 2, 1, true, "project:B/south", "global/north", "global/south")

	if _, err := s.Delete(protocol.MemoryWriteRequest{Scope: "global", Key: "delete", ID: globalNorth}); err != nil {
		t.Fatal(err)
	}
	// A normal removal clears every copy. Simulate a crash after the graph
	// commit by reintroducing a once-valid row into both derived namespaces.
	err := s.cache.Update(func(tx *bolt.Tx) error {
		for _, model := range []*encoder{north, south} {
			b := vectorsForScope(tx, "global").namespace(model)
			if b == nil || b.Get([]byte(globalNorth)) != nil {
				t.Fatal("deleted ID remains cached")
			}
			doc := &indexedMemory{Memory: protocol.Memory{Text: "south"}}
			if err := b.Put([]byte(globalNorth), packVector(vectorKey(model, doc), model.encode(doc.Text))); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = openTestStore(t, path)
	check("project:B", 2, 0, true, "project:B/south", "global/south")
	replaceWords(t, words, northWords)
	check("project:A", 2, 0, false, "project:A/north")
}

func TestLegacyVectorMigrationResumesAndChecksIdentity(t *testing.T) {
	dir := t.TempDir()
	words := filepath.Join(dir, "words")
	t.Setenv("BIGBRAIN_EMBEDDINGS", words)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".7")
	replaceWords(t, words, southWords)
	south, err := loadEmbeddings(words)
	if err != nil {
		t.Fatal(err)
	}
	replaceWords(t, words, northWords)
	north, err := loadEmbeddings(words)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "graph.lbug")
	s := openTestStore(t, path)
	const valid = vectorBatchSize + 3
	const total = valid + 3
	// Build the pre-upgrade scope/ID layout, including a zero vector,
	// changed text, a damaged CRC, a valid other encoder and a revoked ID.
	rows := make(map[string][]byte)
	var otherID, damagedID string
	for i := range total {
		term := "north"
		if i == 0 {
			term = "unknown"
		}
		id := recordForTest(t, s, protocol.RecordRequest{Scope: "global", Key: fmt.Sprint(i), Text: term, Source: "fixture"}).ID
		model := north
		switch i {
		case valid:
			term = "old text"
		case valid + 2:
			model, otherID = south, id
		}
		doc := &indexedMemory{Memory: protocol.Memory{Text: term}}
		rows[id] = packVector(vectorKey(model, doc), model.encode(term))
		if i == valid+1 {
			damagedID = id
			rows[id][len(rows[id])-1] ^= 1
		}
	}
	if err := s.openVectorCache(); err != nil {
		t.Fatal(err)
	}
	err = s.cache.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucket([]byte("global"))
		if err != nil {
			return err
		}
		for id, data := range rows {
			if err := b.Put([]byte(id), data); err != nil {
				return err
			}
		}
		return b.Put([]byte("revoked"), rows[otherID])
	})
	if err != nil {
		t.Fatal(err)
	}
	checkRows := func(model *encoder, namespaced, legacy int) {
		t.Helper()
		err := s.cache.View(func(tx *bolt.Tx) error {
			b := vectorsForScope(tx, "global")
			space := b.namespace(model)
			if space == nil || space.Stats().KeyN != namespaced || b.legacy.Stats().KeyN != legacy || b.legacy.Get([]byte("revoked")) != nil {
				t.Fatalf("expected %d namespaced and %d legacy entries", namespaced, legacy)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	q := protocol.QueryRequest{Scope: "global", Text: "lookup", Mode: "hybrid", Limit: protocol.MaxQueryLimit}
	calls := countDocumentEncodes(t, s)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err = s.QueryWithProgress(ctx, q, func(p protocol.IndexProgress) {
		if p.Phase == "migration" && p.Completed == vectorBatchSize {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || *calls != 0 {
		t.Fatalf("interrupted migration: %v, encodes %d", err, *calls)
	}
	checkRows(north, vectorBatchSize, total-vectorBatchSize)
	// Every live ID still has exactly one row across both layouts.
	err = s.cache.View(func(tx *bolt.Tx) error {
		b := vectorsForScope(tx, "global")
		for id, data := range rows {
			old, new := b.legacy.Get([]byte(id)), b.namespace(north).Get([]byte(id))
			if (old == nil) == (new == nil) || !(slices.Equal(old, data) || slices.Equal(new, data)) {
				t.Fatalf("lost, duplicated or altered entry %q", id)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = openTestStore(t, path)
	calls = countDocumentEncodes(t, s)
	var events []protocol.IndexProgress
	got, err := s.QueryWithProgress(t.Context(), q, func(p protocol.IndexProgress) { events = append(events, p) })
	want := []protocol.IndexProgress{
		{Phase: "migration", Scope: "global", Total: 3}, {Phase: "migration", Scope: "global", Total: 3, Completed: 3},
		{Phase: "recalculation", Scope: "global", Total: 3}, {Phase: "recalculation", Scope: "global", Total: 3, Completed: 3},
	}
	if err != nil || got.Count != total-1 || *calls != 3 || !slices.Equal(events, want) {
		t.Fatalf("resumed migration: %+v, %v; %d encodes, events %+v", got, err, *calls, events)
	}
	checkRows(north, total, 2)
	// Simulate a cache already rebuilt by a version that retained damaged slots.
	err = s.cache.Update(func(tx *bolt.Tx) error {
		b := vectorsForScope(tx, "global")
		if b.legacy.Get([]byte(damagedID)) != nil || !slices.Equal(b.legacy.Get([]byte(otherID)), rows[otherID]) {
			t.Fatal("expected only the damaged legacy slot to be discarded during recalculation")
		}
		return b.legacy.Put([]byte(damagedID), rows[damagedID])
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = openTestStore(t, path)
	calls = countDocumentEncodes(t, s)
	got = queryForTest(t, s, q)
	if *calls != 0 || got.Count != total-1 || got.Fallback != "" {
		t.Fatalf("cleanup of damaged duplicate: %d encodes, result %+v", *calls, got)
	}
	checkRows(north, total, 2)
	replaceWords(t, words, southWords)
	calls = countDocumentEncodes(t, s)
	got = queryForTest(t, s, q)
	if *calls != total-1 || got.Count != 0 || got.Fallback != "" {
		t.Fatalf("other encoder: %d encodes, result %+v", *calls, got)
	}
	checkRows(south, total, 1)
	replaceWords(t, words, northWords)
	calls = countDocumentEncodes(t, s)
	before := s.cache.Stats()
	got = queryForTest(t, s, q)
	after := s.cache.Stats()
	if *calls != 0 || before.TxStats.GetWrite() != after.TxStats.GetWrite() || got.Count != total-1 {
		t.Fatalf("return to migrated encoder: %d encodes, result %+v", *calls, got)
	}
}

func TestVectorNamespaceRetentionCommitsWithFirstBatch(t *testing.T) {
	dir := t.TempDir()
	s := &Store{cachePath: filepath.Join(dir, "vectors")}
	if err := s.openVectorCache(); err != nil {
		t.Fatal(err)
	}
	defer s.cache.Close()
	index := func(scope string) *scopeIndex {
		idx := buildIndex([]protocol.Memory{{ID: "id", Text: "north"}})
		idx.scope = scope
		return idx
	}
	a, b := index("project:A"), index("project:B")
	var models []*encoder
	for i := range maxVectorNamespaces + 1 {
		path := filepath.Join(dir, fmt.Sprint(i))
		replaceWords(t, path, fmt.Sprintf("1 2\nnorth 1 %d\n", i))
		model, err := loadEmbeddings(path)
		if err != nil {
			t.Fatal(err)
		}
		models = append(models, model)
	}
	use := func(idx *scopeIndex, model *encoder, wantEncodes int) {
		t.Helper()
		encodes := 0
		encode := model.encode
		model.encode = func(text string) []float32 {
			encodes++
			return encode(text)
		}
		defer func() { model.encode = encode }()
		var progress []protocol.IndexProgress
		err := s.indexVectors(t.Context(), idx, model, func(p protocol.IndexProgress) { progress = append(progress, p) })
		if err != nil || encodes != wantEncodes || (len(progress) > 0) != (wantEncodes > 0) {
			t.Fatalf("index %s: %v, events %v, encodes %d, want %d", idx.scope, err, progress, encodes, wantEncodes)
		}
	}
	use(b, models[0], 1)
	for _, m := range models[:maxVectorNamespaces] {
		use(a, m, 1)
	}
	use(a, models[0], 0) // A hit must not renew the oldest namespace.
	newest := models[maxVectorNamespaces]
	damaged := packVector(vectorKey(newest, a.docs["id"]), nil)
	damaged[len(damaged)-1] ^= 1
	err := s.cache.Update(func(tx *bolt.Tx) error {
		legacy, err := tx.CreateBucket([]byte(a.scope))
		if err != nil {
			return err
		}
		return legacy.Put([]byte("id"), damaged)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	encode := newest.encode
	newest.encode = func(text string) []float32 { cancel(); return encode(text) }
	err = s.indexVectors(ctx, a, newest, nil)
	newest.encode = encode
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled insertion: %v", err)
	}
	check := func(present []*encoder, absent *encoder, wantLegacy []byte) {
		t.Helper()
		err := s.cache.View(func(tx *bolt.Tx) error {
			spaces := vectorsForScope(tx, a.scope)
			if !slices.Equal(spaces.legacy.Get([]byte("id")), wantLegacy) {
				t.Fatal("legacy cleanup did not commit with its replacement")
			}
			if spaces.namespaces.Stats().BucketN != maxVectorNamespaces+1 || spaces.namespace(absent) != nil {
				t.Fatalf("unexpected namespaces in %s", a.scope)
			}
			for _, m := range present {
				if bucket := spaces.namespace(m); bucket == nil || bucket.Get([]byte("id")) == nil {
					t.Fatal("retained encoder lost its row")
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check(models[:maxVectorNamespaces], newest, damaged)
	use(a, newest, 1)
	check(models[1:], models[0], nil)
	use(a, models[1], 0)
	b.indexedBy = nil
	use(b, models[0], 0) // Eviction affected only A.
	use(a, models[0], 1)
}

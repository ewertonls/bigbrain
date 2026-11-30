package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestCutoffSnapshotReusesPopulatedVectors(t *testing.T) {
	dir := t.TempDir()
	words := filepath.Join(dir, "words")
	if err := os.WriteFile(words, []byte("4 2\nlookup 1 0\nfirst 3 4\nsecond 4 3\nopposite -1 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("BIGBRAIN_EMBEDDINGS", words)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "")
	path, err := modelsettings.File()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	save := func(global float64, project *float64) {
		t.Helper()
		cfg := modelsettings.Settings{Version: 1, MinCosine: &global}
		cfg.SetCutoff("project:A", project)
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".pending", data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".pending", path); err != nil {
			t.Fatal(err)
		}
	}
	db := openTestStore(t, filepath.Join(dir, "db.lbug"))
	defer db.Close()
	recordForTest(t, db, protocol.RecordRequest{Scope: "project:A", Key: "a", Text: "first", Source: "test"})
	recordForTest(t, db, protocol.RecordRequest{Scope: "global", Key: "g", Text: "second", Source: "test"})
	recordForTest(t, db, protocol.RecordRequest{Scope: "global", Key: "negative", Text: "opposite", Source: "test"})
	calls := countDocumentEncodes(t, db)
	encoder := db.model
	q := protocol.QueryRequest{Scope: "project:A", IncludeGlobal: true, Mode: "hybrid", Text: "lookup"}
	changed := false
	got, err := db.QueryWithProgress(t.Context(), q, func(p protocol.IndexProgress) {
		if !changed && p.Phase == "recalculation" {
			save(.5, new(.9))
			changed = true
		}
	})
	if err != nil || !changed || got.Fallback != "" || got.Count != 2 || *calls != 3 {
		t.Fatalf("in-flight word2vec query: %+v, encodes %d, changed %t, %v", got, *calls, changed, err)
	}
	cacheWrites := func() int64 {
		stats := db.cache.Stats()
		return stats.TxStats.GetWrite()
	}
	populated := cacheWrites()
	if populated == 0 {
		t.Fatal("expected initial vector-cache writes")
	}
	assertCount := func(want int, fallback string) {
		t.Helper()
		got := queryForTest(t, db, q)
		if got.Count != want || got.Fallback != fallback {
			t.Fatalf("got %+v, want %d with fallback %q", got, want, fallback)
		}
		if db.model != encoder || *calls != 3 || cacheWrites() != populated {
			t.Fatalf("cutoff change replaced the encoder or incurred %d document encodes and %d cache writes", *calls-3, cacheWrites()-populated)
		}
	}
	assertCount(0, "") // project .9 excludes both populated scopes
	save(.7, nil)
	assertCount(1, "") // inherited global cutoff retains only the .8 match
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "-1")
	assertCount(3, "") // the endpoint admits a cosine of exactly -1
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "NaN")
	assertCount(0, "invalid_vector_cutoff")
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	assertCount(0, "vector_index_disabled")
}

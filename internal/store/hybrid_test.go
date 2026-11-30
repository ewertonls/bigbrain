package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestHybridExplainsSemanticAndGraphResults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "")
	model := filepath.Join(dir, "model.txt")
	if err := os.WriteFile(model, []byte("3 2\ncar 1 0\nautomobile 1 0\nforest 0 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIGBRAIN_EMBEDDINGS", model)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	path := filepath.Join(dir, "db.lbug")
	db := openTestStore(t, path)
	seed := recordForTest(t, db, protocol.RecordRequest{Key: "d", Scope: "project:A", Text: "car", Source: "Decision"})
	evidence := recordForTest(t, db, protocol.RecordRequest{Key: "e", Scope: "global", Text: "evidence", Source: "Trial"})
	link := linkForTest(t, db, protocol.LinkRequest{Key: "l", Scope: "project:A", FromID: evidence.ID, ToID: seed.ID, Kind: "supports", Source: "Review", Weight: 2})
	q := protocol.QueryRequest{Scope: "project:A", Text: "automobile", Mode: "hybrid", IncludeGlobal: true}
	got := queryForTest(t, db, q)
	if got.Fallback != "" || got.Count != 2 || got.Matches[0].ID != seed.ID || got.Matches[0].Reason.Kind != "vector" || got.Matches[0].Reason.Cosine != 1 || got.Matches[0].Source != "Decision" {
		t.Fatalf("semantic match: %+v", got)
	}
	n := got.Matches[1]
	if n.ID != evidence.ID || n.Source != "Trial" || n.Reason.GraphScore <= 0 || n.Reason.Path == nil || n.Reason.Path.Direction != "reverse" || n.Reason.Path.RelationshipID != link.ID || n.Reason.Path.Source != "Review" {
		t.Fatalf("graph match: %+v", n)
	}
	q.IncludeGlobal = false
	if private := queryForTest(t, db, q); private.Count != 1 || private.Matches[0].Reason.Path != nil {
		t.Fatalf("scope leak: %+v", private)
	}
	noVocabulary := protocol.QueryRequest{Scope: "project:A", Text: "nonvocabulary", Mode: "hybrid"}
	if got := queryForTest(t, db, noVocabulary); got.Fallback != "no_query_embedding" {
		t.Fatalf("query coverage: %+v", got)
	}
	if got := queryForTest(t, db, protocol.QueryRequest{Scope: "global", Text: "automobile", Mode: "hybrid"}); got.Fallback != "no_visible_embeddings" {
		t.Fatalf("scope coverage: %+v", got)
	}
	q.Text = "car"
	q.IncludeGlobal = true
	q.Mode = "associative"
	baseline := queryForTest(t, db, q)
	db.Close()
	for _, test := range []struct{ index, path, want string }{
		{"off", model, "vector_index_disabled"}, {"", model + ".missing", "model_unavailable"}, {"", "", "model_not_configured"},
	} {
		t.Setenv("BIGBRAIN_EMBEDDINGS", test.path)
		t.Setenv("BIGBRAIN_VECTOR_INDEX", test.index)
		db = openTestStore(t, path)
		q.Mode = "hybrid"
		actual := queryForTest(t, db, q)
		if actual.Fallback != test.want || !reflect.DeepEqual(actual.Matches, baseline.Matches) || actual.Count != baseline.Count {
			t.Fatalf("fallback %s: %+v", test.want, actual)
		}
		db.Close()
	}
}

func installedModelSettings(t *testing.T) (modelsettings.Settings, modelsettings.Reference) {
	t.Helper()
	bundle := os.Getenv("BIGBRAIN_BLINK_BUNDLE")
	if bundle == "" {
		t.Skip("set BIGBRAIN_BLINK_BUNDLE to the verified release")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("BIGBRAIN_EMBEDDINGS", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "")
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	directory := t.TempDir()
	models, err := modelcatalog.New(directory).Search("blink-multilingual")
	if err != nil || len(models) != 1 {
		t.Fatalf("multilingual entry: %v, %v", models, err)
	}
	ref := modelsettings.Reference{ID: models[0].ID, Revision: models[0].Revision}
	if err := os.CopyFS(filepath.Join(directory, ref.ID, ref.Revision), os.DirFS(bundle)); err != nil {
		t.Fatal(err)
	}
	return modelsettings.Settings{Version: 1, Directory: directory}, ref
}

func saveModelSettings(t *testing.T, cfg modelsettings.Settings) {
	t.Helper()
	path, err := modelsettings.File()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".new", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
}

func TestModelSettingsRefreshBetweenHybridQueries(t *testing.T) {
	cfg, ref := installedModelSettings(t)
	cfg.Global = &ref
	saveModelSettings(t, cfg)
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "db.lbug"), raceSafeMaxDBSize)
	defer db.Close()
	for _, scope := range []string{"project:A", "global"} {
		recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "queue-" + scope, Text: "queue", Source: "test"})
	}
	q := protocol.QueryRequest{Scope: "project:A", IncludeGlobal: true, Text: "queue", Mode: "hybrid"}
	reset := false
	got, err := db.QueryWithProgress(t.Context(), q, func(p protocol.IndexProgress) {
		if !reset && p.Phase == "recalculation" {
			cfg.Global = nil
			saveModelSettings(t, cfg)
			reset = true
		}
	})
	if err != nil || !reset || got.Fallback != "" || len(got.Matches) != 2 {
		t.Fatalf("query overlapping reset: %+v, %v (reset %t)", got, err, reset)
	}
	for _, m := range got.Matches {
		if m.Reason.Cosine < .999 {
			t.Errorf("%s lost its query model: %+v", m.Scope, m.Reason)
		}
	}
	if next := queryForTest(t, db, q); next.Fallback != "model_not_configured" {
		t.Fatalf("next query missed the reset: %+v", next)
	}
	if db.model != nil {
		t.Fatal("retained the encoder after the last selection was reset")
	}
}

func TestModelSettingsCachedProjectModel(t *testing.T) {
	cfg, ref := installedModelSettings(t)
	cfg.SetSelection("project:A", &ref)
	saveModelSettings(t, cfg)
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "db.lbug"), raceSafeMaxDBSize)
	defer db.Close()
	recordForTest(t, db, protocol.RecordRequest{Scope: "global", Key: "queue", Text: "queue", Source: "test"})
	q := protocol.QueryRequest{Scope: "project:A", IncludeGlobal: true, Text: "queue", Mode: "hybrid"}
	checkHit := func() {
		t.Helper()
		got := queryForTest(t, db, q)
		if got.Fallback != "" || len(got.Matches) != 1 || got.Matches[0].Reason.Cosine < .999 {
			t.Fatalf("configured project lost its vector match: %+v", got)
		}
	}
	checkHit()
	model := db.model
	other := q
	other.Scope = "project:B"
	if got := queryForTest(t, db, other); got.Fallback != "model_not_configured" {
		t.Fatalf("unconfigured project: %+v", got)
	}
	if db.indexes["global"].indexedBy != model {
		t.Fatal("the unconfigured project invalidated the shared index")
	}
	checkHit()
	if db.model != model {
		t.Fatal("reloaded the encoder when returning to the configured project")
	}

	if err := os.Chmod(cfg.Directory, 0770); err != nil {
		t.Fatal(err)
	}
	if got := queryForTest(t, db, q); got.Fallback != "model_incompatible" {
		t.Fatalf("expected a fallback for a writable store: %+v", got)
	}
	if err := os.Chmod(cfg.Directory, 0700); err != nil {
		t.Fatal(err)
	}
	checkHit()
}

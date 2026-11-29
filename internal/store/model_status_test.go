package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestModelStatusDoesNotReplaceQueryEncoder(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "")
	path := filepath.Join(root, "words")
	if err := os.WriteFile(path, []byte("1 2\nqueue 1 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIGBRAIN_EMBEDDINGS", path)
	s := &Store{}
	model, _, fallback := s.vectorModel("project:A")
	if model == nil || fallback != "" {
		t.Fatal(fallback)
	}
	idx := &scopeIndex{indexedBy: model}
	s.indexes = map[string]*scopeIndex{"project:A": idx}
	t.Setenv("BIGBRAIN_EMBEDDINGS", "")
	active, err := s.ModelStatus(protocol.ModelStatusRequest{Scope: "project:B"})
	if err != nil || active.Fallback != "model_not_configured" || active.Ready {
		t.Fatalf("unexpected status: %+v, %v", active, err)
	}
	if s.model != model || s.activeModel.path != path || idx.indexedBy != model {
		t.Fatal("status evicted the query encoder or its populated index")
	}
}

func TestModelStatusReusesVerificationUntilFilesChange(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "words")
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("BIGBRAIN_EMBEDDINGS", path)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "")
	replaceWords(t, path, northWords)
	s := &Store{}
	status := func() protocol.ActiveModel {
		t.Helper()
		active, err := s.ModelStatus(protocol.ModelStatusRequest{Scope: "global"})
		if err != nil {
			t.Fatal(err)
		}
		return active
	}
	first := status()
	if !first.Ready || first.MinCosine == nil || status().MinCosine != first.MinCosine || s.model != nil {
		t.Fatal("cold status did not reuse the verified model metadata")
	}
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", ".75")
	if next := status(); !next.Ready || next.MinCosine == nil || *next.MinCosine != .75 || next.CutoffSource != "environment" {
		t.Fatalf("status reused the old cutoff: %+v", next)
	}
	replaceWords(t, path, "broken")
	if next := status(); next.Ready || next.State != "incompatible" {
		t.Fatalf("status missed changed model files: %+v", next)
	}
	replaceWords(t, path, southWords)
	if next := status(); !next.Ready {
		t.Fatalf("status missed the repaired model: %+v", next)
	}
	model, cutoff, fallback := s.vectorModel("global")
	if model == nil || len(model.encode("lookup")) == 0 || cutoff != .75 || fallback != "" {
		t.Fatal("the first hybrid query must load a working encoder")
	}
}

func TestModelStatusRechecksStorePermissions(t *testing.T) {
	cfg, ref := installedModelSettings(t)
	cfg.Global = &ref
	saveModelSettings(t, cfg)
	s := &Store{}
	checkStatus := func(mode os.FileMode, want string) {
		t.Helper()
		if err := os.Chmod(cfg.Directory, mode); err != nil {
			t.Fatal(err)
		}
		status, err := s.ModelStatus(protocol.ModelStatusRequest{Scope: "global"})
		if err != nil || status.State != want || status.Ready != (want == "ready") {
			t.Fatalf("store mode %o: got %+v, %v; want %s", mode, status, err, want)
		}
	}
	// Warm the status cache before any query loads the model.
	checkStatus(0700, "ready")
	checkStatus(0770, "incompatible")
	checkStatus(0700, "ready")
	model, _, fallback := s.vectorModel("global")
	if model == nil || fallback != "" {
		t.Fatalf("could not load the model: %s", fallback)
	}
	checkStatus(0770, "incompatible")
	checkStatus(0700, "ready")
	if s.model != model {
		t.Fatal("checking permissions evicted the query encoder")
	}
}

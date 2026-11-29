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
	if s.model != model || s.modelPath != path || idx.indexedBy != model {
		t.Fatal("status evicted the query encoder or its populated index")
	}
}

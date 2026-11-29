package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
	"golang.org/x/sys/unix"
)

// Check file identity between queries. A query holds one immutable set of
// weights and tokenizer rules for both its documents and its search text.
type modelFile struct {
	device, inode uint64
	size          int64
	mtime, ctime  unix.Timespec
	directory     bool
}

func statModelFile(path string, pinned bool) (modelFile, error) {
	var info unix.Stat_t
	stat := unix.Stat
	if pinned {
		stat = unix.Lstat
	}
	if err := stat(path, &info); err != nil {
		return modelFile{}, &os.PathError{Op: "stat", Path: path, Err: err}
	}
	return modelFile{
		device: uint64(info.Dev), inode: uint64(info.Ino), size: info.Size,
		mtime: info.Mtim, ctime: info.Ctim, directory: info.Mode&unix.S_IFMT == unix.S_IFDIR,
	}, nil
}

func modelFiles(path string, pinned bool) ([]modelFile, error) {
	info, err := statModelFile(path, pinned)
	if err != nil {
		return nil, err
	}
	if !info.directory {
		return []modelFile{info}, nil
	}
	// A changed directory can also contain an unexpected fourth file.
	files := []modelFile{info}
	for _, name := range []string{"config.json", "tokenizer.json", "model.safetensors"} {
		f, err := statModelFile(filepath.Join(path, name), pinned)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// These variables belong to the serving process. A query carries only its scope.
func (s *Store) vectorModel(scope string) (*encoder, string) {
	if os.Getenv("BIGBRAIN_VECTOR_INDEX") == "off" {
		return s.clearModel("vector_index_disabled", nil)
	}
	if path := os.Getenv("BIGBRAIN_EMBEDDINGS"); path != "" {
		return s.loadVectorModel(scope, path, nil)
	}
	cfg, err := modelsettings.Read()
	if err != nil {
		return s.clearModel("model_settings_invalid", err)
	}
	ref, _ := cfg.Selection(scope)
	if ref.ID == "" {
		if len(cfg.Projects) == 0 {
			return s.clearModel("model_not_configured", nil)
		}
		// Another project's next query can reuse the resident model and indexes.
		return nil, "model_not_configured"
	}
	dir, _, err := cfg.ModelsDirectory()
	if err != nil {
		return s.clearModel("model_settings_invalid", err)
	}
	bundle, err := modelcatalog.New(dir).Resolve(ref.ID, ref.Revision)
	if err != nil {
		return s.clearModel("model_incompatible", err)
	}
	return s.loadVectorModel(scope, bundle.Path, &bundle)
}

func (s *Store) loadVectorModel(scope, path string, bundle *modelcatalog.Bundle) (*encoder, string) {
	pinned := bundle != nil
	files, err := modelFiles(path, pinned)
	if err == nil && path == s.modelPath && pinned == s.modelPinned && slices.Equal(s.modelFiles, files) {
		if pinned {
			if err := bundle.CheckStorePath(); err != nil {
				return s.replaceModel(path, pinned, nil, nil, "model_incompatible", err)
			}
		}
		return s.model, s.vectorFallback
	}
	failure := "model_unavailable"
	var cutoff float64
	if pinned {
		failure = "model_incompatible"
		m, inspectErr := bundle.Inspect()
		switch {
		case inspectErr != nil:
			err = inspectErr
			files = nil // Permissions can change without replacing model files.
		case m.Installed:
			cutoff = m.DefaultMinCosine
		case m.Problem != "":
			err = errors.New(m.Problem)
		default:
			failure, err = "model_missing", fmt.Errorf("missing installed revision %s", path)
		}
	}
	var model *encoder
	if err == nil {
		model, err = loadEmbeddings(path)
		if err == nil {
			var after []modelFile
			after, err = modelFiles(path, pinned)
			if err == nil && !slices.Equal(files, after) {
				err = fmt.Errorf("model files changed during loading")
				files = nil // Retry with a coherent snapshot on the next query.
			}
		}
	}
	if err != nil {
		return s.replaceModel(path, pinned, files, nil, failure, err)
	}
	if pinned {
		model.minCosine = cutoff
		log.Printf("Loaded configured model %s for %s (minimum cosine %g)", path, scope, cutoff)
	}
	return s.replaceModel(path, pinned, files, model, "", nil)
}

func (s *Store) clearModel(fallback string, err error) (*encoder, string) {
	return s.replaceModel("", false, nil, nil, fallback, err)
}

func (s *Store) replaceModel(path string, pinned bool, files []modelFile, model *encoder, fallback string, err error) (*encoder, string) {
	if s.model != model {
		for _, idx := range s.indexes {
			idx.indexedBy = nil
		}
	}
	s.model, s.modelPath, s.modelPinned, s.modelFiles, s.vectorFallback = model, path, pinned, files, fallback
	if err != nil {
		if s.modelError != err.Error() {
			log.Printf("Hybrid fallback %s for %q: %v. Check the local model settings and files.", fallback, path, err)
		}
		s.modelError = err.Error()
	} else {
		s.modelError = ""
	}
	return s.model, s.vectorFallback
}

func (s *Store) queryVector(ctx context.Context, request protocol.QueryRequest, indexes collection, progress func(protocol.IndexProgress)) ([]float32, string, error) {
	model, fallback := s.vectorModel(request.Scope)
	if model == nil {
		return nil, fallback, nil
	}
	vector := model.encode(request.Text)
	if len(vector) == 0 {
		return nil, "no_query_embedding", nil
	}
	count := 0
	for _, idx := range indexes {
		if err := s.indexVectors(ctx, idx, model, progress); err != nil {
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			log.Printf("Cannot use embedding cache %s: %v. Stop BigBrain and move the cache aside to rebuild.", s.cachePath, err)
			return nil, "vector_cache_unavailable", nil
		}
		count += idx.embeddedDocs
	}
	if count == 0 {
		return nil, "no_visible_embeddings", nil
	}
	return vector, "", nil
}

// Seed scores are frozen before adding a single graph contribution per target.
func (s *Store) hybrid(request protocol.QueryRequest, indexes collection, lexical []protocol.Match, vector []float32, limit int) ([]protocol.Match, error) {
	pool := max(limit, protocol.DefaultMaxNeighbors)
	byID := make(map[string]protocol.Match, len(lexical))
	for _, m := range lexical {
		m.Reason.Score = m.Reason.BM25 / (1 + m.Reason.BM25)
		byID[m.ID] = m
	}
	for _, v := range indexes.nearest(vector, pool) {
		if v.Reason.Cosine < s.model.minCosine {
			break
		}
		m, ok := byID[v.ID]
		if !ok {
			m = v
		} else {
			m.Reason.Kind = "hybrid"
			m.Reason.Cosine = v.Reason.Cosine
		}
		m.Reason.Score += 0.65 * v.Reason.Cosine
		byID[m.ID] = m
	}
	seeds := rankedMatches(byID)
	hits, err := s.propagate(request, indexes, seeds[:min(pool, len(seeds))], true)
	if err != nil {
		return nil, err
	}
	for id, hit := range hits {
		match, direct := byID[id]
		if direct {
			match.Reason.Kind = "hybrid"
		} else {
			match.Memory = hit.memory.Memory
			match.Reason.Kind = "relationship"
		}
		hit.explain(&match.Reason)
		match.Reason.Score += hit.score
		byID[id] = match
	}
	return rankedMatches(byID), nil
}

func rankedMatches(byID map[string]protocol.Match) []protocol.Match {
	matches := make([]protocol.Match, 0, len(byID))
	for _, m := range byID {
		matches = append(matches, m)
	}
	slices.SortFunc(matches, func(a, b protocol.Match) int {
		if order := cmp.Compare(b.Reason.Score, a.Reason.Score); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return matches
}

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

// Resolve both fields from one settings snapshot and the serving process's environment.
func (s *Store) vectorModel(scope string) (*encoder, float64, string) {
	if os.Getenv("BIGBRAIN_VECTOR_INDEX") == "off" {
		return nil, 0, "vector_index_disabled"
	}
	path, raw := os.Getenv("BIGBRAIN_EMBEDDINGS"), os.Getenv("BIGBRAIN_VECTOR_MIN_COSINE")
	var cfg modelsettings.Settings
	var err error
	if path == "" || raw == "" {
		cfg, err = modelsettings.Read()
		if err != nil {
			s.clearModel("model_settings_invalid", err)
			return nil, 0, "model_settings_invalid"
		}
	}
	cutoff, _ := cfg.Cutoff(scope)
	if raw != "" {
		value, err := modelsettings.ParseCutoff(raw)
		if err != nil {
			return nil, 0, "invalid_vector_cutoff"
		}
		cutoff = &value
	}
	var model *encoder
	var fallback string
	if path == "" {
		model, fallback = s.configuredModel(cfg, scope)
	} else {
		model, fallback = s.loadModel(path, nil)
	}
	if model == nil {
		return nil, 0, fallback
	}
	if cutoff == nil {
		cutoff = model.defaultMinCosine
	}
	if cutoff == nil {
		return nil, 0, "model_cutoff_required"
	}
	return model, *cutoff, ""
}

func (s *Store) configuredModel(cfg modelsettings.Settings, scope string) (*encoder, string) {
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
	return s.loadModel(bundle.Path, &bundle)
}

func (s *Store) loadModel(path string, bundle *modelcatalog.Bundle) (*encoder, string) {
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
	var pinnedModel modelcatalog.Model
	if pinned {
		failure = "model_incompatible"
		var inspectErr error
		pinnedModel, inspectErr = bundle.Inspect()
		switch {
		case inspectErr != nil:
			err = inspectErr
			files = nil // Permissions can change without replacing model files.
		case pinnedModel.Problem != "":
			err = errors.New(pinnedModel.Problem)
		case !pinnedModel.Installed:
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
		model.defaultMinCosine = &pinnedModel.DefaultMinCosine
		log.Printf("Loaded configured model %s", path)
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

type queryEmbedding struct {
	vector    []float32
	minCosine float64
}

func (s *Store) queryVector(ctx context.Context, request protocol.QueryRequest, indexes collection, progress func(protocol.IndexProgress)) (queryEmbedding, string, error) {
	model, cutoff, fallback := s.vectorModel(request.Scope)
	if model == nil {
		return queryEmbedding{}, fallback, nil
	}
	vector := model.encode(request.Text)
	if len(vector) == 0 {
		return queryEmbedding{}, "no_query_embedding", nil
	}
	count := 0
	for _, idx := range indexes {
		if err := s.indexVectors(ctx, idx, model, progress); err != nil {
			if ctx.Err() != nil {
				return queryEmbedding{}, "", ctx.Err()
			}
			log.Printf("Cannot use embedding cache %s: %v. Stop BigBrain and move the cache aside to rebuild.", s.cachePath, err)
			return queryEmbedding{}, "vector_cache_unavailable", nil
		}
		count += idx.embeddedDocs
	}
	if count == 0 {
		return queryEmbedding{}, "no_visible_embeddings", nil
	}
	return queryEmbedding{vector, cutoff}, "", nil
}

// Seed scores are frozen before adding a single graph contribution per target.
func (s *Store) hybrid(request protocol.QueryRequest, indexes collection, lexical []protocol.Match, embedding queryEmbedding, limit int) ([]protocol.Match, error) {
	pool := max(limit, protocol.DefaultMaxNeighbors)
	byID := make(map[string]protocol.Match, len(lexical))
	for _, m := range lexical {
		m.Reason.Score = m.Reason.BM25 / (1 + m.Reason.BM25)
		byID[m.ID] = m
	}
	for _, v := range indexes.nearest(embedding.vector, pool) {
		if v.Reason.Cosine < embedding.minCosine {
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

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

// A status probe retains verification metadata, never a second set of weights.
type modelInspection struct {
	path   string
	pinned bool
	files  []modelFile
	modelMetadata
	fallback, problem string
}

func (m modelInspection) matches(path string, pinned bool, files []modelFile) bool {
	return m.path == path && m.pinned == pinned && slices.Equal(m.files, files)
}

func (s *Store) loadModel(path string, bundle *modelcatalog.Bundle, inspectOnly bool) modelInspection {
	pinned := bundle != nil
	files, err := modelFiles(path, pinned)
	// A store ancestor's permissions can change while the model files stay the same.
	if err == nil && (!pinned || bundle.CheckStorePath() == nil) {
		if s.activeModel.matches(path, pinned, files) {
			return s.activeModel
		}
		if inspectOnly && s.inspectedModel.matches(path, pinned, files) {
			return s.inspectedModel
		}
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
	result := modelInspection{path: path, pinned: pinned, files: files}
	if err != nil {
		result.fallback, result.problem = failure, err.Error()
		model = nil
	} else {
		if pinned {
			model.defaultMinCosine = &pinnedModel.DefaultMinCosine
			log.Printf("Loaded configured model %s", path)
		}
		result.modelMetadata = model.modelMetadata
	}
	if !inspectOnly {
		s.setQueryModel(model, result)
	} else if err == nil {
		s.inspectedModel = result
	}
	return result
}

func (s *Store) setQueryModel(model *encoder, result modelInspection) {
	if s.model != model {
		for _, idx := range s.indexes {
			idx.indexedBy = nil
		}
	}
	if result.problem != "" && s.activeModel.problem != result.problem {
		log.Printf("Hybrid fallback %s for %q: %s. Check the local model settings and files.", result.fallback, result.path, result.problem)
	}
	s.model, s.activeModel = model, result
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

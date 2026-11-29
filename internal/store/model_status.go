package store

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Queries and status resolve the same immutable model and settings snapshot.
// Status may also describe saved fields bypassed by explicit daemon overrides.
func (s *Store) vectorModel(scope string) (*encoder, float64, string) {
	state := s.resolveVectorModel(scope, false)
	if !state.Ready {
		return nil, 0, state.Fallback
	}
	return s.model, *state.MinCosine, ""
}

func (s *Store) ModelStatus(req protocol.ModelStatusRequest) (protocol.ActiveModel, error) {
	return s.resolveVectorModel(req.Scope, true), nil
}

func (s *Store) resolveVectorModel(scope string, describe bool) protocol.ActiveModel {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()
	path, raw := os.Getenv("BIGBRAIN_EMBEDDINGS"), os.Getenv("BIGBRAIN_VECTOR_MIN_COSINE")
	off := os.Getenv("BIGBRAIN_VECTOR_INDEX") == "off"
	st := protocol.ActiveModel{}
	if off && !describe {
		st.Fallback = "vector_index_disabled"
		return st
	}
	var cfg modelsettings.Settings
	var cfgErr error
	if describe || path == "" || raw == "" {
		cfg, cfgErr = modelsettings.Read()
	}
	var bundle *modelcatalog.Bundle
	var resolveErr error
	if path == "" || describe {
		st.ModelConfiguration, bundle, resolveErr = cfg.Describe(scope)
	}
	st.VectorEnabled, st.VectorSource = !off, "default"
	if cfgErr != nil {
		st.DirectorySource, st.ModelsDirectory = "unavailable", ""
		st.Model, st.CutoffSource, st.MinCosine = protocol.ModelIdentity{Source: "unavailable"}, "unavailable", nil
	}
	if path != "" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			absolute = path
		}
		st.Model = protocol.ModelIdentity{Source: "environment", PathSource: "environment", Path: absolute}
		st.MinCosine, st.CutoffSource = cfg.Cutoff(scope)
		if cfgErr != nil {
			st.CutoffSource = "unavailable"
		}
	}
	var cutoffErr error
	if raw != "" {
		value, err := modelsettings.ParseCutoff(raw)
		cutoffErr = err
		st.CutoffSource, st.MinCosine = "environment", nil
		if err == nil {
			st.MinCosine = &value
		}
	}
	if off {
		st.VectorSource, st.Fallback, st.State = "environment", "vector_index_disabled", "disabled"
		st.Problem = "Unset BIGBRAIN_VECTOR_INDEX in the daemon environment and restart the daemon to enable vector search."
		return st
	}
	if cfgErr != nil && (path == "" || raw == "") {
		if !describe {
			s.setQueryModel(nil, modelInspection{fallback: "model_settings_invalid", problem: cfgErr.Error()})
		}
		st.Fallback, st.State, st.Problem = "model_settings_invalid", "invalid_settings", cfgErr.Error()
		return st
	}
	if cutoffErr != nil {
		st.State, st.Fallback, st.Problem = "invalid_cutoff", "invalid_vector_cutoff", cutoffErr.Error()
		return st
	}
	var model modelInspection
	switch {
	case path != "":
		model = s.loadModel(path, nil, describe)
	case st.Model.ID == "":
		model.fallback = "model_not_configured"
	case resolveErr != nil:
		model.fallback, model.problem = "model_incompatible", resolveErr.Error()
		if st.ModelsDirectory == "" {
			model.fallback = "model_settings_invalid"
		}
	default:
		model = s.loadModel(bundle.Path, bundle, describe)
	}
	if model.fallback != "" {
		st.Fallback = model.fallback
		keepProjectModel := model.fallback == "model_not_configured" && len(cfg.Projects) > 0
		if describe {
			st.State, st.Problem = modelProblem(model.fallback, st.Model, model.problem)
		} else if model.path == "" && !keepProjectModel {
			s.setQueryModel(nil, model)
		}
		return st
	}
	if path != "" {
		st.Model.Format = model.format
		if m := model.catalog; m != nil {
			st.Model.ID, st.Model.Repo, st.Model.Revision = m.ID, m.Repo, m.Revision
			st.Model.IdentitySource = "catalog"
		}
	}
	if st.MinCosine == nil {
		st.MinCosine = model.defaultMinCosine
		if model.format == "blink" && st.MinCosine != nil {
			st.CutoffSource = "catalog"
		}
	}
	if st.MinCosine == nil {
		st.Fallback, st.State = "model_cutoff_required", "cutoff_required"
		st.Problem = "Set a cutoff for this local model with bigbrain model cutoff --set VALUE."
		return st
	}
	st.State, st.Ready = "ready", true
	return st
}

func modelProblem(reason string, model protocol.ModelIdentity, detail string) (string, string) {
	switch reason {
	case "model_missing":
		return "missing", "Run bigbrain model install " + model.ID + " or choose the directory containing this revision."
	case "model_incompatible":
		return "incompatible", detail + ". Choose a verified revision or move the damaged bundle aside before reinstalling."
	case "model_not_configured":
		return "unconfigured", "Select an installed model to enable hybrid retrieval."
	case "model_settings_invalid":
		return "invalid_settings", detail
	default:
		if _, err := os.Stat(model.Path); errors.Is(err, os.ErrNotExist) {
			return "missing", detail + ". Point BIGBRAIN_EMBEDDINGS in the daemon environment at an existing model."
		}
		return "incompatible", detail + ". Check the daemon's BIGBRAIN_EMBEDDINGS path and model format."
	}
}

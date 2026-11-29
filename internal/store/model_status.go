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
	model, state := s.resolveVectorModel(scope, false)
	if !state.Ready {
		return nil, 0, state.Fallback
	}
	return model, *state.MinCosine, ""
}

func (s *Store) ModelStatus(req protocol.ModelStatusRequest) (protocol.ActiveModel, error) {
	// Inspect another scope without replacing the encoder or invalidating
	// in-memory document indexes used by an ongoing sequence of queries.
	probe := Store{model: s.model, modelPath: s.modelPath, modelPinned: s.modelPinned,
		modelFiles: s.modelFiles, modelError: s.modelError, vectorFallback: s.vectorFallback}
	_, state := probe.resolveVectorModel(req.Scope, true)
	return state, nil
}

func (s *Store) resolveVectorModel(scope string, describe bool) (*encoder, protocol.ActiveModel) {
	path, raw := os.Getenv("BIGBRAIN_EMBEDDINGS"), os.Getenv("BIGBRAIN_VECTOR_MIN_COSINE")
	off := os.Getenv("BIGBRAIN_VECTOR_INDEX") == "off"
	st := protocol.ActiveModel{}
	if off && !describe {
		st.Fallback = "vector_index_disabled"
		return nil, st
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
		return nil, st
	}
	if cfgErr != nil && (path == "" || raw == "") {
		s.replaceModel("", false, nil, nil, "model_settings_invalid", cfgErr)
		st.Fallback, st.State, st.Problem = "model_settings_invalid", "invalid_settings", cfgErr.Error()
		return nil, st
	}
	if cutoffErr != nil {
		st.State, st.Fallback, st.Problem = "invalid_cutoff", "invalid_vector_cutoff", cutoffErr.Error()
		return nil, st
	}
	var model *encoder
	switch {
	case path != "":
		model, st.Fallback = s.loadModel(path, nil)
	case st.Model.ID == "":
		_, st.Fallback = s.replaceModel("", false, nil, nil, "model_not_configured", nil)
	case resolveErr != nil:
		reason := "model_incompatible"
		if st.ModelsDirectory == "" {
			reason = "model_settings_invalid"
		}
		_, st.Fallback = s.replaceModel("", false, nil, nil, reason, resolveErr)
	default:
		model, st.Fallback = s.loadModel(bundle.Path, bundle)
	}
	if model == nil {
		if describe {
			st.State, st.Problem = modelProblem(st.Fallback, st.Model, s.modelError)
		}
		return nil, st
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
		return nil, st
	}
	st.State, st.Ready = "ready", true
	return model, st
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

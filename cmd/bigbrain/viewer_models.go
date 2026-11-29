package main

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

type modelInput struct {
	Scope  string `json:"scope"`
	Value  string `json:"value,omitempty"`
	Action string `json:"action,omitempty"`
	Job    string `json:"job,omitempty"`
}

// Only transient transfer state belongs to the pane. Settings and installed
// models are always read from the same stores used by the CLI.
type installJob struct {
	ID        string `json:"id"`
	Model     string `json:"model"`
	Directory string `json:"directory"`
	State     string `json:"state"`
	Phase     string `json:"phase,omitempty"`
	File      string `json:"file,omitempty"`
	Received  int64  `json:"received"`
	Total     int64  `json:"total"`
	Problem   string `json:"problem,omitempty"`
}

type viewerInstall struct {
	mu     sync.Mutex
	job    installJob
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
}

func (i *viewerInstall) start(dir, id string) (installJob, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed {
		return installJob{}, invalid("This Explorer is closing.")
	}
	if i.cancel != nil {
		return i.job, invalid("An installation is already running in this Explorer.")
	}
	ctx, cancel := context.WithCancel(context.Background())
	i.cancel, i.done = cancel, make(chan struct{})
	i.job = installJob{ID: rand.Text(), Model: id, Directory: dir, State: "running", Phase: "starting"}
	go func() {
		defer cancel()
		_, err := modelcatalog.New(dir).Install(ctx, id, func(p modelcatalog.Progress) {
			i.mu.Lock()
			i.job.Phase, i.job.File, i.job.Received, i.job.Total = p.Phase, p.File, p.Received, p.Total
			i.mu.Unlock()
		})
		i.mu.Lock()
		defer i.mu.Unlock()
		switch {
		case err == nil:
			i.job.State = "installed"
		case errors.Is(err, context.Canceled):
			i.job.State = "canceled"
		default:
			i.job.State, i.job.Problem = "failed", err.Error()
		}
		i.cancel = nil
		close(i.done)
	}()
	return i.job, nil
}

func (i *viewerInstall) status(cancelID string) (installJob, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if cancelID != "" {
		if i.job.ID != cancelID {
			return installJob{}, invalid("The displayed installation has changed. Refresh its status.")
		}
		if i.cancel != nil {
			i.cancel()
		}
	}
	return i.job, nil
}

func (i *viewerInstall) stop() {
	i.mu.Lock()
	i.closed = true
	done := i.done
	if i.cancel != nil {
		i.cancel()
	}
	i.mu.Unlock()
	if done != nil {
		<-done
	}
}

var viewerModelTools = []struct {
	name, description string
	write             bool
}{
	{"model_status", "Read saved intent and the serving daemon's active model.", false},
	{"model_catalog", "Search the local catalog and check installed revisions.", false},
	{"model_directories", "Browse directories for the global models location.", false},
	{"model_job", "Read the current model installation progress.", false},
	{"model_edit", "Save an explicit model selection, inheritance or global directory.", true},
	{"model_install", "Start an explicit installation from the pinned catalog.", true},
	{"model_cancel", "Cancel the displayed installation.", true},
}

func (v *viewer) modelOperation(ctx context.Context, op string, q modelInput) (any, error) {
	b, err := v.currentBinding(ctx, true)
	if err != nil {
		return nil, err
	}
	if q.Scope != "global" && q.Scope != b.Scope {
		return nil, invalid("Select global or the project's bound scope.")
	}
	switch op {
	case "model_status":
		return getModelStatus(ctx, b.Database, q.Scope), nil
	case "model_edit":
		switch q.Action {
		case "use":
			if q.Value == "" {
				return nil, invalid("Select an installed model.")
			}
		case "dir": // The model directory is shared by all projects.
			if q.Scope != "global" {
				return nil, invalid("Change the models directory in global settings.")
			}
		case "inherit", "reset":
			if (q.Action == "inherit") == (q.Scope == "global") || q.Value != "" {
				return nil, invalid("Use inherit for a project or reset for global settings.")
			}
		default:
			return nil, invalid("Unknown model setting.")
		}
		if _, err := writeModelSettings(q.Action, q.Scope, q.Value); err != nil {
			return nil, protocol.NewError("MODEL_SETTINGS_ERROR", err.Error())
		}
		return struct{}{}, nil
	case "model_job":
		return v.install.status("")
	case "model_cancel":
		if q.Job == "" {
			return nil, invalid("Choose the displayed installation to cancel.")
		}
		return v.install.status(q.Job)
	}
	cfg, err := modelsettings.Read()
	if err != nil {
		return nil, protocol.NewError("MODEL_SETTINGS_ERROR", err.Error())
	}
	dir, _, err := cfg.ModelsDirectory()
	if err != nil {
		return nil, protocol.NewError("MODEL_SETTINGS_ERROR", err.Error())
	}
	switch op {
	case "model_directories":
		return modelDirectories(dir, q.Value)
	case "model_catalog":
		models, err := modelcatalog.New(dir).Search(q.Value)
		if err != nil {
			return nil, protocol.NewError("MODEL_STORE_ERROR", err.Error())
		}
		return models, nil
	case "model_install":
		if _, err := modelcatalog.New(dir).Resolve(q.Value, ""); err != nil {
			return nil, protocol.NewError("MODEL_INSTALL_FAILED", err.Error())
		}
		return v.install.start(dir, q.Value)
	}
	return nil, invalid("Unknown model operation.")
}

type directoryChoices struct {
	Path     string   `json:"path"`
	Parent   string   `json:"parent"`
	Children []string `json:"children"`
}

func modelDirectories(configured, path string) (directoryChoices, error) {
	if path == "" {
		path = configured
		for path != filepath.Dir(path) {
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				break
			}
			path = filepath.Dir(path)
		}
	}
	if !filepath.IsAbs(path) {
		return directoryChoices{}, invalid("Choose an absolute directory.")
	}
	path = filepath.Clean(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		return directoryChoices{}, protocol.NewError("MODEL_STORE_ERROR", err.Error())
	}
	result := directoryChoices{Path: path, Parent: filepath.Dir(path), Children: []string{}}
	for _, e := range entries {
		if e.IsDir() {
			result.Children = append(result.Children, e.Name())
		}
	}
	return result, nil
}

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

type configuredSelection struct {
	Scope    string `json:"scope"`
	Source   string `json:"source"`
	ID       string `json:"id,omitempty"`
	Revision string `json:"revision,omitempty"`
	Path     string `json:"path,omitempty"`
	State    string `json:"state"`
	Problem  string `json:"problem,omitempty"`
}

type modelConfiguration struct {
	Directory  string                `json:"models_directory"`
	Source     string                `json:"directory_source"`
	Configured []configuredSelection `json:"configured"`
}

func configureModel(o *options, action, scope, arg string, reset bool) (any, error) {
	var cfg modelsettings.Settings
	var err error
	if (action == "dir" || action == "cutoff") && arg == "" && !reset {
		cfg, err = modelsettings.Read()
	} else {
		cfg, err = writeModelSettings(action, scope, arg)
	}
	if err != nil {
		return nil, protocol.NewError("MODEL_SETTINGS_ERROR", err.Error())
	}
	if action == "cutoff" {
		value, source := cfg.Cutoff(scope)
		if o.json {
			return struct {
				Scope     string   `json:"scope"`
				Source    string   `json:"source"`
				MinCosine *float64 `json:"min_cosine"`
			}{scope, source, value}, nil
		}
		if value == nil {
			return fmt.Sprintf("No persistent minimum cosine is configured for %s.\n", scope), nil
		}
		return fmt.Sprintf("Configured minimum cosine for %s (%s)  %g\n", scope, source, *value), nil
	}
	dir, source, err := cfg.ModelsDirectory()
	if err != nil {
		return nil, protocol.NewError("MODEL_SETTINGS_ERROR", err.Error())
	}
	scopes := []string{scope}
	if action == "dir" {
		scopes = []string{"global"}
		for id := range cfg.Projects {
			scopes = append(scopes, "project:"+id)
		}
		sort.Strings(scopes[1:])
	}
	result := modelConfiguration{Directory: dir, Source: source}
	catalog := modelcatalog.New(dir)
	checked := make(map[modelsettings.Reference]configuredSelection)
	for _, scope := range scopes {
		ref, source := cfg.Selection(scope)
		s, ok := checked[ref]
		if !ok {
			s = inspectSelection(catalog, ref)
			checked[ref] = s
		}
		s.Scope, s.Source = scope, source
		result.Configured = append(result.Configured, s)
	}
	if o.json {
		return result, nil
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Models directory (%s)  %s\n", result.Source, dir)
	for _, s := range result.Configured {
		fmt.Fprintf(&out, "Configured %s (%s)  %s", s.Scope, s.Source, s.State)
		if s.ID != "" {
			fmt.Fprintf(&out, "  %s@%s  %s", s.ID, s.Revision, s.Path)
		}
		fmt.Fprintln(&out)
		if s.Problem != "" {
			fmt.Fprintln(&out, s.Problem)
		}
	}
	return out.String(), nil
}

func inspectSelection(store *modelcatalog.Store, ref modelsettings.Reference) configuredSelection {
	if ref.ID == "" {
		return configuredSelection{State: "unconfigured"}
	}
	s := configuredSelection{ID: ref.ID, Revision: ref.Revision, State: "incompatible"}
	bundle, err := store.Resolve(ref.ID, ref.Revision)
	if err != nil {
		s.Problem = err.Error()
		return s
	}
	s.Path = bundle.Path
	m, err := bundle.Inspect()
	if err == nil {
		s.ID, s.Revision = m.ID, m.Revision
	}
	s.State, s.Problem = installedState(m, err)
	return s
}

func installedState(m modelcatalog.Model, err error) (string, string) {
	switch {
	case err != nil:
		return "incompatible", err.Error()
	case m.Installed:
		return "installed", ""
	case m.Problem != "":
		return "incompatible", m.Problem + ". Move the damaged revision aside and reinstall it."
	default:
		return "missing", "Run bigbrain model install " + m.ID + " or choose the directory containing this revision."
	}
}

func writeModelSettings(action, scope, arg string) (modelsettings.Settings, error) {
	path, err := modelsettings.File()
	if err != nil {
		return modelsettings.Settings{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return modelsettings.Settings{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var saved modelsettings.Settings
	err = updateStateWithReader(ctx, path, modelsettings.ReadFile, func(s *modelsettings.Settings) error {
		if action == "dir" {
			if arg == "" {
				s.Directory = ""
			} else if err := s.SetDirectory(arg); err != nil {
				return err
			}
		}
		// Commands that report a models directory must resolve it before committing.
		dir, _, err := s.ModelsDirectory()
		if action != "cutoff" && err != nil {
			return err
		}
		switch action {
		case "cutoff":
			var cutoff *float64
			if arg != "" {
				value, err := modelsettings.ParseCutoff(arg)
				if err != nil {
					return err
				}
				cutoff = &value
			}
			s.SetCutoff(scope, cutoff)
		case "use":
			id, rev, pinned := strings.Cut(arg, "@")
			if id == "" {
				return errors.New("supply a model ID before the revision")
			}
			if pinned && rev == "" {
				return errors.New("supply a revision after @")
			}
			m := inspectSelection(modelcatalog.New(dir), modelsettings.Reference{ID: id, Revision: rev})
			if m.State != "installed" {
				return fmt.Errorf("cannot select %q (%s): %s", arg, m.State, m.Problem)
			}
			s.SetSelection(scope, &modelsettings.Reference{ID: m.ID, Revision: m.Revision})
		case "inherit", "reset":
			s.SetSelection(scope, nil)
		}
		s.Version = 1
		saved = *s
		return nil
	})
	return saved, err
}

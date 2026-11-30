// Package modelsettings resolves persistent model choices shared by the CLI and daemon.
package modelsettings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
	"golang.org/x/sys/unix"
)

type Reference struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}

type Settings struct {
	Version          int                  `json:"version"`
	Directory        string               `json:"models_directory,omitempty"`
	Global           *Reference           `json:"global,omitempty"`
	Projects         map[string]Reference `json:"projects,omitempty"`
	MinCosine        *float64             `json:"min_cosine,omitempty"`
	ProjectMinCosine map[string]*float64  `json:"project_min_cosine,omitempty"`
}

func File() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
		if runtime.GOOS == "darwin" {
			dir = filepath.Join(home, "Library", "Application Support")
		}
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("the user configuration directory must be absolute")
	}
	return filepath.Join(dir, "bigbrain", "models.json"), nil
}

// DataDirectory is BigBrain's existing shared data root on Linux and macOS.
func DataDirectory() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "bigbrain"), nil
}

func Read() (Settings, error) {
	path, err := File()
	if err != nil {
		return Settings{}, err
	}
	return ReadFile(path)
}

// A broken link, device or FIFO must never block a serving daemon or be
// silently replaced by the next settings edit.
func ReadFile(path string) (Settings, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Settings{}, err
	}
	if !info.Mode().IsRegular() {
		return Settings{}, fmt.Errorf("%s must be a regular settings file", path)
	}
	var s Settings
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Settings{}, fmt.Errorf("read model settings %s: %w", path, err)
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return Settings{}, fmt.Errorf("expected a single settings object in %s", path)
	}
	if err := s.validate(); err != nil {
		return Settings{}, fmt.Errorf("read model settings %s: %w", path, err)
	}
	return s, nil
}

func (s Settings) validate() error {
	if s.Version != 1 {
		return fmt.Errorf("unsupported model settings version %d", s.Version)
	}
	if s.Directory != "" && !validDirectory(s.Directory) {
		return errors.New("the configured models directory must be an absolute path")
	}
	if s.Global != nil && (s.Global.ID == "" || s.Global.Revision == "") {
		return errors.New("the global model requires an ID and pinned revision")
	}
	for id, ref := range s.Projects {
		if !protocol.ValidProjectID(id) || ref.ID == "" || ref.Revision == "" {
			return fmt.Errorf("invalid model selection for project %q", id)
		}
	}
	if s.MinCosine != nil && !validCutoff(*s.MinCosine) {
		return errors.New("global minimum cosine must be finite and between -1 and 1")
	}
	for id, value := range s.ProjectMinCosine {
		if !protocol.ValidProjectID(id) || value == nil || !validCutoff(*value) {
			return fmt.Errorf("invalid minimum cosine for project %q", id)
		}
	}
	return nil
}

func validCutoff(value float64) bool { return value >= -1 && value <= 1 }

func ParseCutoff(raw string) (float64, error) {
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || !validCutoff(value) {
		return 0, fmt.Errorf("minimum cosine %q must be a finite number between -1 and 1", raw)
	}
	return value, nil
}

// Cutoff resolves only persisted overrides. The serving process supplies its
// environment and the default for the model actually loaded for the query.
func (s Settings) Cutoff(scope string) (*float64, string) {
	if id, ok := strings.CutPrefix(scope, "project:"); ok && s.ProjectMinCosine[id] != nil {
		return s.ProjectMinCosine[id], "project"
	}
	if s.MinCosine != nil {
		return s.MinCosine, "global"
	}
	return nil, "default"
}

func (s *Settings) SetCutoff(scope string, value *float64) {
	if scope == "global" {
		s.MinCosine = value
		return
	}
	id := strings.TrimPrefix(scope, "project:")
	if value == nil {
		delete(s.ProjectMinCosine, id)
		return
	}
	if s.ProjectMinCosine == nil {
		s.ProjectMinCosine = make(map[string]*float64)
	}
	s.ProjectMinCosine[id] = value
}

func validDirectory(path string) bool {
	return filepath.IsAbs(path) && !strings.ContainsRune(path, '\x00')
}

func (s *Settings) SetDirectory(path string) error {
	if !validDirectory(path) {
		return errors.New("use an absolute path for the models directory")
	}
	path = filepath.Clean(path)
	info, err := os.Lstat(path)
	switch {
	case err == nil && !info.IsDir():
		return fmt.Errorf("%s must be a real directory", path)
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return err
	}
	s.Directory = path
	return nil
}

func (s Settings) ModelsDirectory() (path, source string, err error) {
	if s.Directory != "" {
		return s.Directory, "global", nil
	}
	data, err := DataDirectory()
	if err != nil || !filepath.IsAbs(data) {
		return "", "", errors.New("Set XDG_DATA_HOME to an absolute path or configure an absolute home directory.")
	}
	return filepath.Join(data, "models"), "default", nil
}

// The zero reference leaves hybrid retrieval unconfigured until explicitly selected.
func (s Settings) Selection(scope string) (Reference, string) {
	if id, project := strings.CutPrefix(scope, "project:"); project {
		if ref, ok := s.Projects[id]; ok {
			return ref, "project"
		}
	}
	if s.Global != nil {
		return *s.Global, "global"
	}
	return Reference{}, "default"
}

func (s *Settings) SetSelection(scope string, ref *Reference) {
	if scope == "global" {
		s.Global = ref
		return
	}
	id := strings.TrimPrefix(scope, "project:")
	if ref == nil {
		delete(s.Projects, id)
		return
	}
	if s.Projects == nil {
		s.Projects = make(map[string]Reference)
	}
	s.Projects[id] = *ref
}

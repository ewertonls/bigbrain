package modelsettings

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestDirectoryDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "relative")
	cfg := Settings{}
	dir, source, err := cfg.ModelsDirectory()
	if err != nil || source != "default" || dir != filepath.Join(home, ".local/share/bigbrain/models") {
		t.Fatalf("default model directory: %q, %s, %v", dir, source, err)
	}
	config := filepath.Join(home, ".config")
	if runtime.GOOS == "darwin" {
		config = filepath.Join(home, "Library/Application Support")
	}
	for _, value := range []string{"", "relative"} {
		t.Setenv("XDG_CONFIG_HOME", value)
		if path, err := File(); err != nil || path != filepath.Join(config, "bigbrain/models.json") {
			t.Fatalf("default settings file with XDG_CONFIG_HOME=%q: %q, %v", value, path, err)
		}
	}
	config, data := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", data)
	if path, err := File(); err != nil || path != filepath.Join(config, "bigbrain/models.json") {
		t.Fatalf("XDG settings file: %q, %v", path, err)
	}
	if dir, source, err := cfg.ModelsDirectory(); err != nil || source != "default" || dir != filepath.Join(data, "bigbrain/models") {
		t.Fatalf("XDG model directory: %q, %s, %v", dir, source, err)
	}
}

func TestProjectSelectionPrecedence(t *testing.T) {
	global, project := Reference{"model-a", "revision-a"}, Reference{"model-b", "revision-b"}
	cfg := Settings{}
	cfg.SetSelection("global", &global)
	cfg.SetSelection("project:A", &project)
	if got, source := cfg.Selection("project:A"); got != project || source != "project" {
		t.Fatalf("project override: %+v, %s", got, source)
	}
	if got, source := cfg.Selection("project:B"); got != global || source != "global" {
		t.Fatalf("inherited choice: %+v, %s", got, source)
	}
	cfg.SetSelection("project:A", nil)
	if got, source := cfg.Selection("project:A"); got != global || source != "global" {
		t.Fatalf("project reset: %+v, %s", got, source)
	}
	cfg.SetSelection("global", nil)
	if got, source := cfg.Selection("project:A"); got != (Reference{}) || source != "default" {
		t.Fatalf("built-in choice: %+v, %s", got, source)
	}
}

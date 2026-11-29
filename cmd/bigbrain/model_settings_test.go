package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
	"golang.org/x/sys/unix"
)

func modelSettingsFile(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	path, err := modelsettings.File()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestModelSettingsPreserveConcurrentEdits(t *testing.T) {
	path := modelSettingsFile(t)
	const writers = 12
	ref := modelsettings.Reference{ID: "blink-multilingual", Revision: "de97a396996d93b039aa48463ab34f5459657529"}
	cfg := modelsettings.Settings{Version: 1, Global: &ref, Projects: make(map[string]modelsettings.Reference)}
	for i := range writers {
		cfg.Projects[fmt.Sprintf("p%d", i)] = ref
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() {
			<-start
			var out, diagnostic bytes.Buffer
			err := run([]string{"model", "inherit", "--project", fmt.Sprintf("p%d", i), "--json"}, &out, &diagnostic)
			if err != nil {
				t.Errorf("inherit p%d: %s, %v", i, &out, err)
			}
			err = run([]string{"model", "cutoff", "--project", fmt.Sprintf("p%d", i), "--set", "0"}, &out, &diagnostic)
			if err != nil {
				t.Errorf("cutoff p%d: %v", i, err)
			}
		})
	}
	finished := make(chan struct{})
	go func() { wg.Wait(); close(finished) }()
	close(start)
	for {
		s, err := modelsettings.Read()
		if err != nil || s.Global == nil || *s.Global != ref || s.Version != 1 {
			t.Fatalf("reader saw incomplete settings: %+v, %v", s, err)
		}
		select {
		case <-finished:
			s, err = modelsettings.Read()
			if err != nil || len(s.Projects) != 0 || len(s.ProjectMinCosine) != writers || s.Global == nil || *s.Global != ref {
				t.Fatalf("lost a concurrent edit: %+v, %v", s, err)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatalf("settings permissions: %v, %v", info, err)
			}
			return
		default:
		}
	}
}

func TestModelSettingsRejectInvalidEdits(t *testing.T) {
	path := modelSettingsFile(t)
	t.Setenv("BIGBRAIN_EMBEDDINGS", "/session/override")
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	storeDir := filepath.Join(t.TempDir(), "shared models")
	if _, err := writeModelSettings("dir", "", storeDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(storeDir); !os.IsNotExist(err) {
		t.Fatalf("directory setting created a store: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil || bytes.Contains(before, []byte("override")) || bytes.Contains(before, []byte("off")) {
		t.Fatalf("session leaked into settings: %s, %v", before, err)
	}
	link := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"dir", "relative"}, {"dir", path}, {"dir", link}, {"dir", storeDir, "--reset"},
		{"use", "/session/override", "--global"}, {"use", "blink-multilingual", "--global"},
		{"use", "blink-multilingual@wrong", "--global"}, {"use", "blink-multilingual@", "--project", "A"},
		{"inherit", "--global"}, {"use", "blink-multilingual", "--global", "--project", "A"},
	} {
		var out, diagnostic bytes.Buffer
		args = append([]string{"model"}, append(args, "--json")...)
		err := run(args, &out, &diagnostic)
		var reply protocol.Response
		if err == nil || json.Unmarshal(out.Bytes(), &reply) != nil || reply.Error == nil {
			t.Fatalf("%v: %s, %v", args, &out, err)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("failed operation changed settings: %s, %v", after, err)
		}
	}
	for _, bad := range []string{`{"`, `{"version":2}`, `{"version":1,"future":true}`, `{"version":1,"models_directory":"relative"}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := writeModelSettings("reset", "global", ""); err == nil {
			t.Fatal("overwrote unreadable configuration", bad)
		}
		after, err := os.ReadFile(path)
		if err != nil || string(after) != bad {
			t.Fatalf("damaged file changed: %s, %v", after, err)
		}
	}
}

func TestModelSettingsRejectSpecialFiles(t *testing.T) {
	path := modelSettingsFile(t)
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := modelsettings.Read(); err == nil {
		t.Fatal("read a FIFO as settings")
	}
	if _, err := writeModelSettings("reset", "global", ""); err == nil {
		t.Fatal("replaced a FIFO with settings")
	}
}

func TestCutoffEditsAreScopedAndAtomic(t *testing.T) {
	path := modelSettingsFile(t)
	// Cutoff edits only need the configuration home.
	t.Setenv("HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "0.85")
	// A pre-cutoff settings file. Cutoff edits must keep the old model pins.
	old := `{"version":1,"global":{"id":"old-model","revision":"old-revision"}}`
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	command := func(args ...string) error {
		out.Reset()
		return run(append([]string{"--json", "model", "cutoff"}, args...), &out, &diagnostics)
	}
	check := func(scope string, value *float64, source string, args ...string) {
		t.Helper()
		if err := command(args...); err != nil {
			t.Fatal(err, out.String())
		}
		var reply struct {
			Result struct {
				Scope, Source string
				MinCosine     *float64 `json:"min_cosine"`
			}
		}
		if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		got := reply.Result
		if got.Scope != scope || got.Source != source || (value == nil) != (got.MinCosine == nil) ||
			(value != nil && *got.MinCosine != *value) {
			t.Fatal("wrong configured cutoff", out.String())
		}
	}
	check("global", nil, "default", "--global")
	check("global", new(-1.0), "global", "--global", "--set", "-1")
	check("project:A", new(0.0), "project", "--set", "0", "--project", "A")
	check("project:B", new(-1.0), "global", "--project", "B")
	check("global", new(1.0), "global", "--set", "1", "--global")
	check("project:A", new(1.0), "global", "--reset", "--project", "A")
	check("global", nil, "default", "--reset", "--global")
	before, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(before, []byte("old-revision")) || bytes.Contains(before, []byte("0.85")) {
		t.Fatal(string(before), err)
	}
	for _, bad := range [][]string{
		{"--set", "-1.01"}, {"--set", "1.01"}, {"--set", "NaN"}, {"--set", "+Inf"}, {"--set", "-Inf"},
		{"--set", "1e999"}, {"--set", "none"}, {"--set", ""}, {"--set", "0", "--reset"},
	} {
		if err := command(append(bad, "--global")...); err == nil || !json.Valid(out.Bytes()) {
			t.Fatalf("accepted %v or lost JSON output: %s, %v", bad, &out, err)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("invalid input changed persisted settings", bad, err)
		}
	}
	for _, invalid := range []string{`{"version":1,"min_cosine":-1.1}`, `{"version":1,"project_min_cosine":{"A":2}}`,
		`{"version":1,"project_min_cosine":{"A":null}}`, `{"version":1,"min_cosine":"NaN"}`} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if err := command("--set", "0", "--global"); err == nil {
			t.Fatal("overwrote invalid persistent cutoff", invalid)
		}
	}
}

func TestModelSettingsFailedDirectoryResetPreservesOverride(t *testing.T) {
	path := modelSettingsFile(t)
	t.Setenv("HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	dir := t.TempDir()
	if _, err := writeModelSettings("dir", "", dir); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	err = run([]string{"model", "dir", "--reset", "--json"}, &stdout, &stderr)
	var reply protocol.Response
	if err == nil || json.Unmarshal(stdout.Bytes(), &reply) != nil || reply.Error == nil || reply.Error.Code != "MODEL_SETTINGS_ERROR" {
		t.Fatalf("reset with no default directory: %s, %v", &stdout, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("failed reset changed settings: %s, %v", after, err)
	}
}

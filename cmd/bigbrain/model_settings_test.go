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
			if err != nil || len(s.Projects) != 0 || s.Global == nil || *s.Global != ref {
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

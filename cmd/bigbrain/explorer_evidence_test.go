package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoredArtifactPresenceStaysInsideWorkspace(t *testing.T) {
	workspace, foreign := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "run.log"), []byte("success"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreign, filepath.Join(workspace, "other")); err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string]string{
		"run.log": "present", filepath.Join(workspace, "run.log"): "present",
		"missing.log": "missing", filepath.Join(foreign, "private"): "uninspected",
		"../private": "uninspected", "other/private": "uninspected", "urn:runner:4": "uninspected",
	} {
		if got := localArtifactStatus(workspace, ref); got != want {
			t.Errorf("reference %q: got %q, want %q", ref, got, want)
		}
	}
}

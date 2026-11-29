package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckpointGuidanceWithoutHandoff(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "state")
	t.Setenv("BIGBRAIN_CODEX_STATE", dir)
	db := filepath.Join(root, "db")
	workspace, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeProject(filepath.Join(workspace, localProjectFile), "project"); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, event, source string
		policy              sessionPolicy
		want                string
	}{
		{name: "startup", event: "SessionStart", source: "startup", want: checkpointInstruction},
		{name: "resume", event: "SessionStart", source: "resume", policy: sessionPolicy{DisableBootstrap: true}, want: checkpointInstruction},
		{name: "compact", event: "SessionStart", source: "compact", want: checkpointInstruction},
		{name: "paused", event: "SessionStart", source: "startup", policy: sessionPolicy{Paused: true}},
		{name: "startup disabled", event: "SessionStart", source: "startup", policy: sessionPolicy{DisableStartup: true}},
		{name: "compact disabled", event: "SessionStart", source: "compact", policy: sessionPolicy{DisableCompact: true}},
		{name: "stop", event: "Stop"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := pluginOptions{cwd: workspace, session: tc.name, state: dir}
			b, err := p.bind(t.Context(), db)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.stateDir(); err != nil {
				t.Fatal(err)
			}
			if tc.policy != (sessionPolicy{}) {
				if err := updateState(t.Context(), b.sessionFile(dir, "policy"), func(p *sessionPolicy) error {
					*p = tc.policy
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}

			payload, err := json.Marshal(hookEvent{Session: tc.name, Cwd: workspace, Event: tc.event, Source: tc.source})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := runPluginHook(db, bytes.NewReader(payload), &out); err != nil {
				t.Fatal(err)
			}
			var result struct {
				Output struct {
					Context string `json:"additionalContext"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Output.Context != tc.want {
				t.Fatalf("hook returned %q, want %q", result.Output.Context, tc.want)
			}
			if _, err := os.Stat(b.sessionFile(dir, "drafts")); !os.IsNotExist(err) {
				t.Fatalf("hook created drafts or could not check draft state: %v", err)
			}
		})
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatalf("hook created a database or could not check its path: %v", err)
	}
}

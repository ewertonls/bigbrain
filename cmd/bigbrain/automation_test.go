package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ewertonls/bigbrain/internal/daemon"
)

func automationDatabase(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(daemon.DatabaseFile(dir), nil, 0600); err != nil {
		t.Fatal(err)
	}
	id, err := daemon.ExistingDatabaseID(dir)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAutomationEffectiveSessionPolicy(t *testing.T) {
	v := viewer{dir: t.TempDir()}
	b := binding{Database: t.TempDir(), Scope: "project:a", Workspace: "/a", Session: "s", Agent: "parent"}
	id := automationDatabase(t, b.Database)
	policy := func(body string) (any, error) {
		r := httptest.NewRequest("POST", "/api/policy", strings.NewReader(body))
		return v.automation(t.Context(), b, r)
	}
	check := func(source, intent, result string, pending int, exhausted bool) {
		t.Helper()
		out, err := v.sessionAutomation(t.Context(), b)
		if err != nil {
			t.Fatal(err)
		}
		got := out.(map[string]any)
		for k, want := range map[string]any{"policy_source": source, "task_intent_state": intent,
			"prepare_result_state": result, "authorized_pending": pending, "hook_retry_limit": 1,
			"task_delivery_limit_reached": exhausted} {
			if got[k] != want {
				t.Fatalf("%s = %v, want %v", k, got[k], want)
			}
		}
	}
	check("default", "disabled", "disabled", 0, false)
	for _, body := range []string{`{"setting":"paused"}`, `{"setting":"task_intent","enabled":true,"enabled":false}`,
		`{"setting":"other","enabled":true}`, `{"setting":"paused","enabled":true,"scope":"project:elsewhere"}`} {
		if _, err := policy(body); err == nil {
			t.Fatalf("policy accepted %s", body)
		}
	}
	check("default", "disabled", "disabled", 0, false)
	if err := writeState(b.sessionFile(v.dir, "policy"), map[string]bool{"disable_bootstrap": true}); err != nil {
		t.Fatal(err)
	}
	check("session", "disabled", "disabled", 0, false)
	if err := writeState(b.sessionFile(v.dir, "policy"), sessionPolicy{TaskIntent: true, PrepareResult: true}); err != nil {
		t.Fatal(err)
	}
	check("session", "database_unavailable", "database_unavailable", 0, false)
	for _, setting := range []string{"task_intent", "prepare_result"} {
		if _, err := policy(`{"setting":"` + setting + `","enabled":true}`); err != nil {
			t.Fatal(err)
		}
		if setting == "task_intent" {
			check("session", "awaiting_host", "disabled", 0, false)
		}
	}
	other := b
	other.Agent = "child"
	now := time.Now().UTC()
	set := func(path string, state any) {
		t.Helper()
		if err := writeState(path, state); err != nil {
			t.Fatal(err)
		}
	}
	set(other.sessionFile(v.dir, "hooks"), observedHooks{"UserPromptSubmit": now})
	set(b.sessionFile(v.dir, "hooks"), observedHooks{"Stop": now})
	check("session", "awaiting_host", "awaiting_host", 0, false)
	set(b.sessionFile(v.dir, "hooks"), observedHooks{"UserPromptSubmit": now})
	check("session", "enabled", "enabled", 0, false)
	if _, err := policy(`{"setting":"paused","enabled":true}`); err != nil {
		t.Fatal(err)
	}
	ds := drafts{}
	for _, status := range []string{"partial", "saving", "uncertain", "draft", "saved", "dismissed"} {
		ds = append(ds, handoffDraft{Origin: b, Status: status, Manifest: &frozenHandoff{}})
	}
	ds = append(ds, handoffDraft{Origin: b, Status: "partial"}, handoffDraft{Origin: other, Status: "partial", Manifest: &frozenHandoff{}})
	set(b.sessionFile(v.dir, "drafts"), ds)
	set(b.taskDeliveries(v.dir, id), make([]taskDelivery, maxTaskDeliveries))
	check("session", "paused", "paused", 3, true)
	if _, err := policy(`{"setting":"prepare_result","enabled":false}`); err != nil {
		t.Fatal(err)
	}
	check("session", "paused", "disabled", 3, true)
	ds[0].Manifest.DatabaseID = id
	ds[1].Manifest.DatabaseID = "replaced"
	set(b.sessionFile(v.dir, "drafts"), ds)
	for _, state := range []struct {
		paused string
		want   int
	}{{"true", 0}, {"false", 1}} {
		status, err := policy(`{"setting":"paused","enabled":` + state.paused + `}`)
		if err != nil {
			t.Fatal(err)
		}
		s := status.(map[string]any)
		if s["authorized_pending"] != 3 || s["retryable_pending"] != state.want {
			t.Fatalf("snapshot with paused=%s: %+v", state.paused, s)
		}
	}
}

func TestAutomationReauthorizeIndividualTriggersAfterDatabaseReplacement(t *testing.T) {
	db := filepath.Join(t.TempDir(), "db")
	v := &viewer{dir: t.TempDir()}
	b := binding{Scope: "project:a", Session: "s", Database: db}
	first := automationDatabase(t, db)
	policy := func(setting string, on bool) (any, error) {
		data, err := json.Marshal(map[string]any{"setting": setting, "enabled": on})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/policy", strings.NewReader(string(data)))
		return v.automation(t.Context(), b, req)
	}
	for _, setting := range []string{"task_intent", "prepare_result"} {
		if _, err := policy(setting, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeState(b.taskDeliveries(v.dir, first), make([]taskDelivery, maxTaskDeliveries)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(db, db+"-old"); err != nil {
		t.Fatal(err)
	}
	if _, err := policy("paused", true); err != nil {
		t.Fatalf("could not pause while database was absent: %v", err)
	}
	second := automationDatabase(t, db)
	for _, view := range []*viewer{v, {dir: v.dir}} {
		status, err := view.sessionAutomation(t.Context(), b)
		if err != nil {
			t.Fatal(err)
		}
		s := status.(map[string]any)
		if s["task_intent_state"] != "database_unavailable" || s["prepare_result_state"] != "database_unavailable" || s["task_delivery_limit_reached"] != false {
			t.Fatalf("replaced database inherited session state: %+v", s)
		}
	}
	if _, err := policy("task_intent", true); err == nil {
		t.Fatal("viewer for previous database authorized replacement")
	}
	v = &viewer{dir: v.dir}
	if _, err := policy("task_intent", true); err != nil {
		t.Fatal(err)
	}
	saved, err := readState[sessionPolicy](b.sessionFile(v.dir, "policy"))
	if err != nil || saved.TriggerDatabase != second || !saved.TaskIntent || saved.PrepareResult || !saved.Paused {
		t.Fatalf("reauthorize one trigger: %+v %v", saved, err)
	}
}

func TestAutomationBindsVisibilityAndValidatesHistory(t *testing.T) {
	workspace := t.TempDir()
	if err := writeProject(filepath.Join(workspace, localProjectFile), "demo"); err != nil {
		t.Fatal(err)
	}
	v := viewer{dir: t.TempDir(), db: t.TempDir(), workspace: pluginOptions{cwd: workspace, session: "s"}}
	b, err := v.currentBinding(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/api/automation", strings.NewReader("{}"))
	for _, state := range []recallState{{IncludeGlobal: true, Source: "manual"}, {}} {
		state.ActivityID, state.Last = "private-receipt", &recallReceipt{Hash: "private-hash"}
		if err := writeState(b.sessionFile(v.dir, "recall"), state); err != nil {
			t.Fatal(err)
		}
		got, err := v.api(t.Context(), r)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(got)
		if err != nil || strings.Contains(string(data), "private-") {
			t.Fatalf("project-only automation returned %s, %v", data, err)
		}
	}
	if err := os.WriteFile(b.sessionFile(v.dir, "drafts"), []byte(`[{"status":"partial"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := v.api(t.Context(), r); err == nil {
		t.Fatal("reported pending count from incomplete history")
	}
	if err := os.WriteFile(filepath.Join(workspace, localProjectFile), []byte("changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r = httptest.NewRequest("POST", "/api/policy", strings.NewReader(`{"setting":"task_intent","enabled":true}`))
	if _, err := v.api(t.Context(), r); err == nil {
		t.Fatal("accepted policy after project identity changed")
	}
	if _, err := os.Stat(b.sessionFile(v.dir, "policy")); !os.IsNotExist(err) {
		t.Fatalf("stale binding policy file: %v", err)
	}
}

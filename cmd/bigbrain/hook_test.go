package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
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

func TestHookReturnsWhenHostNeverFinishesInput(t *testing.T) {
	in, w := io.Pipe()
	defer w.Close()
	start := time.Now()
	var out bytes.Buffer
	if err := runPluginHook("", in, &out); err != nil || out.String() != "{}\n" {
		t.Fatalf("incomplete host input: output=%q err=%v", out.String(), err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("missed the two-second adapter deadline: %v", elapsed)
	}
}

func TestContinuityHookReservesCheckpointBytes(t *testing.T) {
	var matches []protocol.Match
	for i := range 5 {
		var m protocol.Match
		m.ID, m.Scope = strconv.Itoa(i), "project:A"
		m.Text, m.Source = strings.Repeat("a", 1180), strings.Repeat("b", 300)
		matches = append(matches, m)
	}
	bare := projectContext(matches, "", nil)
	prefix := checkpointInstruction + "\n\n"
	full := projectContextWithPrefix(matches, "", nil, prefix)
	if len(prefix)+len(bare.Text) <= contextLimit || full.Receipt.BudgetSkipped == 0 ||
		len(full.Text) > contextLimit || full.Receipt.Bytes != len(full.Text) || !strings.HasPrefix(full.Text, prefix) {
		t.Fatalf("bare=%d header=%d full=%d receipt=%+v", len(bare.Text), len(prefix), len(full.Text), full.Receipt)
	}
}

func TestResultTriggerRequiresCurrentIndependentExecution(t *testing.T) {
	trigger := resultTrigger{"project:A", "episode", "assessment"}
	outcome := protocol.OutcomeReadRecord{
		OutcomeRecord: protocol.OutcomeRecord{Kind: "outcome", ID: "assessment", Scope: "project:A",
			ExecutionID: "run", Result: "failure", TargetKind: "attempt", TargetID: "attempt",
			Verification: protocol.Verification{Kind: "deterministic_check"}},
		Effective: true, IndependentlyVerified: true,
	}
	for _, tc := range []struct {
		name   string
		change func(*protocol.LearningPrepareResult, *protocol.OutcomeReadRecord)
		emit   bool
	}{
		{"failed check", func(*protocol.LearningPrepareResult, *protocol.OutcomeReadRecord) {}, true},
		{"truncated", func(b *protocol.LearningPrepareResult, _ *protocol.OutcomeReadRecord) { b.Truncated = true }, false},
		{"another episode", func(b *protocol.LearningPrepareResult, _ *protocol.OutcomeReadRecord) { b.ExperienceID = "other" }, false},
		{"another assessment", func(_ *protocol.LearningPrepareResult, o *protocol.OutcomeReadRecord) { o.ID = "other" }, false},
		{"another project", func(_ *protocol.LearningPrepareResult, o *protocol.OutcomeReadRecord) { o.Scope = "project:B" }, false},
		{"corrected", func(_ *protocol.LearningPrepareResult, o *protocol.OutcomeReadRecord) { o.Effective = false }, false},
		{"interrupted", func(_ *protocol.LearningPrepareResult, o *protocol.OutcomeReadRecord) { o.Result = "unknown" }, false},
		{"self report", func(_ *protocol.LearningPrepareResult, o *protocol.OutcomeReadRecord) {
			o.Verification.Kind = "agent_assertion"
		}, false},
		{"lost proof", func(_ *protocol.LearningPrepareResult, o *protocol.OutcomeReadRecord) {
			o.IndependentlyVerified = false
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := outcome
			b := protocol.LearningPrepareResult{ExperienceID: trigger.ExperienceID, SourceSnapshot: "snapshot"}
			tc.change(&b, &o)
			raw, err := json.Marshal(o)
			if err != nil {
				t.Fatal(err)
			}
			b.Records = []json.RawMessage{raw}
			key, msg := verifiedResultContext(trigger, b)
			if (key != "") != tc.emit || (msg != "") != tc.emit {
				t.Fatalf("key=%q msg=%q", key, msg)
			}
		})
	}
}

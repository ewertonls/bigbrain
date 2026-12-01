package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestLearningCommandHelp(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"help", "evidence", "record"}, "evidence record --request FILE"},
		{[]string{"--json", "help", "experience", "start"}, "experience start --request FILE"},
		{[]string{"experience", "--json", "read", "-h"}, "experience read [flags]"},
		{[]string{"help", "learning", "prepare"}, "learning prepare --experience ID"},
		{[]string{"help", "application", "record"}, "application record --request FILE"},
		{[]string{"help", "application", "outcome"}, "application outcome --request FILE"},
		{[]string{"help", "knowledge"}, "knowledge read | prepare-restore | revise | delete"},
		{[]string{"help", "knowledge", "prepare-restore"}, "knowledge prepare-restore --id ID --expected-revision N --revert-revision M"},
		{[]string{"help", "knowledge", "revise"}, "knowledge revise --request FILE"},
		{[]string{"help", "advise"}, "advise --task FILE"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := run(tc.args, &stdout, &stderr); err != nil || stderr.Len() != 0 || !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("%v: %q, %q, %v", tc.args, &stdout, &stderr, err)
			}
		})
	}
}

func TestLearningFileScopeAndJSONErrors(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("PATH", t.TempDir())
	if _, err := initProject("A"); err != nil {
		t.Fatal(err)
	}
	fixture := func(name, body string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	const evidence = `{"scope":"project:B","key":"event","text":"Observation","source":"Check","origin":"tool_result","evidence_group_id":"incident","observed_at":"2026-11-01T10:10:00Z","check_receipt":null}`
	b := fixture("b.json", evidence)
	global := fixture("global.json", strings.Replace(evidence, "project:B", "global", 1))
	broken := fixture("broken.json", evidence+"{}")
	revision := fixture("revision.json", `{"scope":"project:B","key":"edit-2","knowledge_id":"family","expected_revision":1,"proposal_id":"proposal","source_snapshot":"`+strings.Repeat("a", 64)+`","review":{"reviewer":"Ada","policy_version":"v1","reviewed_at":"2026-11-01T00:00:00Z"},"revert_revision":null}`)
	task := fixture("task.json", `{"scope":"project:B","include_global":false,"task_id":"build","goal":"Verify package startup","context":{},"context_origins":{},"max_content_bytes":8192,"max_items":1}`)
	pipe := filepath.Join(root, "fifo")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(root, "absent-db")
	for _, tc := range []struct {
		name string
		args []string
		code string
	}{
		{"implicit project", []string{"evidence", "record", "--request", b}, "INVALID_SCOPE"},
		{"explicit wrong project", []string{"evidence", "record", "--project", "A", "--request", b}, "INVALID_SCOPE"},
		{"global must be explicit", []string{"evidence", "record", "--request", global}, "INVALID_SCOPE"},
		{"global cannot relabel private file", []string{"evidence", "record", "--global", "--request", b}, "INVALID_SCOPE"},
		{"request missing", []string{"experience", "start", "--project", "A"}, "INVALID_REQUEST"},
		{"trailing input", []string{"evidence", "record", "--project", "B", "--request", broken}, "INVALID_REQUEST"},
		{"pipe is not a saved request", []string{"evidence", "record", "--project", "B", "--request", pipe}, "INVALID_REQUEST"},
		{"explicit empty pin", []string{"evidence", "record", "--project", "B", "--request", b, "--database-id="}, "INVALID_REQUEST"},
		{"pinned database absent", []string{"evidence", "record", "--project", "B", "--request", b, "--database-id", "original"}, "DATABASE_MISMATCH"},
		{"unknown action", []string{"experience", "complete"}, "INVALID_REQUEST"},
		{"advice missing task", []string{"advise", "--project", "A"}, "INVALID_REQUEST"},
		{"advice foreign task", []string{"advise", "--project", "A", "--task", task}, "INVALID_SCOPE"},
		{"bundle missing episode", []string{"learning", "prepare"}, "INVALID_REQUEST"},
		{"base missing revision", []string{"learning", "prepare", "--experience", "e", "--knowledge", "k"}, "INVALID_REQUEST"},
		{"revision missing family", []string{"learning", "prepare", "--experience", "e", "--expected-revision", "1"}, "INVALID_REQUEST"},
		{"revision foreign project", []string{"knowledge", "revise", "--current-project", "--request", revision}, "INVALID_SCOPE"},
		{"restore missing target", []string{"knowledge", "prepare-restore", "--id", "family", "--expected-revision", "2"}, "INVALID_REQUEST"},
		{"restore target is current", []string{"knowledge", "prepare-restore", "--id", "family", "--expected-revision", "1", "--revert-revision", "1"}, "INVALID_REQUEST"},
		{"revision pinned database absent", []string{"knowledge", "revise", "--project", "B", "--request", revision, "--database-id", "original"}, "DATABASE_MISMATCH"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := append([]string{"--db", db}, tc.args...)
			err := run(append(args, "--json"), &stdout, &stderr)
			var response protocol.Response
			if e := json.Unmarshal(stdout.Bytes(), &response); e != nil {
				t.Fatal(e)
			}
			if err == nil || response.Version != 1 || response.Error == nil || response.Error.Code != tc.code || response.Result != nil || stderr.Len() != 0 {
				t.Fatalf("error %v, stdout %q, stderr %q", err, &stdout, &stderr)
			}
			if _, err := os.Stat(db); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("validation touched database: %v", err)
			}
		})
	}
}

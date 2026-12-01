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
		{[]string{"help", "experience", "list"}, "experience list [--cursor CURSOR] [--limit N]"},
		{[]string{"help", "experience", "inspect"}, "experience inspect --id ID"},
		{[]string{"help", "learning", "prepare"}, "learning prepare --experience ID"},
		{[]string{"help", "application", "record"}, "application record --request FILE"},
		{[]string{"help", "application", "outcome"}, "application outcome --request FILE"},
		{[]string{"help", "knowledge"}, "knowledge read | notices | prepare-restore | revise | reconcile | preview-publication | publish | delete"},
		{[]string{"help", "knowledge", "notices"}, "knowledge notices [--after ID] [--limit N]"},
		{[]string{"help", "knowledge", "prepare-restore"}, "knowledge prepare-restore --id ID --expected-revision N --revert-revision M"},
		{[]string{"help", "knowledge", "revise"}, "knowledge revise --request FILE"},
		{[]string{"help", "knowledge", "reconcile"}, "knowledge reconcile --request FILE"},
		{[]string{"help", "knowledge", "preview-publication"}, "knowledge preview-publication --request FILE"},
		{[]string{"help", "knowledge", "publish"}, "knowledge publish --request FILE --approve"},
		{[]string{"help", "advise"}, "advise --task FILE"},
		{[]string{"help", "advise"}, "procedure_parameters"},
		{[]string{"help", "learning", "submit"}, "knowledge_kind \"procedure\""},
		{[]string{"help", "preference"}, "preference declare | read | delete"},
		{[]string{"help", "preference", "declare"}, "preference declare --request FILE"},
		{[]string{"help", "preference", "read"}, "preference read --request FILE"},
		{[]string{"help", "preference", "delete"}, "preference delete --request FILE"},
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
	const public = `"knowledge_id":"family","expected_revision":1,"public_fields":{"knowledge_kind":"warning","statement":"Check the installed package.","applies_when":{"field":"target.os","op":"eq","value":"linux"},"excluded_when":[],"verification_recipe":["Launch the package."],"approved_source":"Public release notes","review":{"reviewer":"Ada","policy_version":"v1","reviewed_at":"2026-11-01T00:00:00Z"}}`
	preview := fixture("preview.json", `{"scope":"project:B",`+public+`}`)
	conflict := fixture("conflict.json", `{"scope":"project:B","key":"review","supporting":{"knowledge_id":"left","revision":2},"contrary":{"knowledge_id":"right","revision":1},"outcome":"disputed","text":"Results differ.","author":"Ada","rationale":"Both reports cover the target.","source":"Review notes"}`)
	publish := fixture("publish.json", `{"scope":"project:B","key":"release","source_snapshot":"`+strings.Repeat("a", 64)+`",`+public+`}`)
	task := fixture("task.json", `{"scope":"project:B","include_global":false,"task_id":"build","goal":"Verify package startup","context":{},"context_origins":{},"max_content_bytes":8192,"max_items":1}`)
	preference := fixture("preference.json", `{"scope":"project:A","key":"declare-go","user_id":"editor","topic":"language","value":"Go","origin":"explicit_user","source":"Message 12","applies_when":null,"excluded_when":[],"expected_revision":0}`)
	prefRead := fixture("pref-read.json", `{"scope":"global","user_id":"editor","preference_id":"p1","revision":null}`)
	prefDelete := fixture("pref-delete.json", `{"scope":"project:B","key":"remove","user_id":"editor","preference_id":"p1","expected_revision":1}`)
	prefNull := fixture("pref-null.json", `{"scope":"project:B","include_global":false,"task_id":"build","goal":"Verify package startup","context":{},"context_origins":{},"max_content_bytes":8192,"max_items":1,"preference":null}`)
	const taskPrefix = `{"scope":"project:B","include_global":false,"task_id":"build","goal":"Build the package","context":{},"context_origins":{},"max_content_bytes":8192,"max_items":1,`
	procNull := fixture("procedure-null.json", taskPrefix+`"procedure_parameters":null}`)
	procArray := fixture("procedure-array.json", taskPrefix+`"procedure_parameters":[]}`)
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
		{"preference scope always explicit", []string{"preference", "declare", "--request", preference}, "INVALID_SCOPE"},
		{"preference conflicting scopes", []string{"preference", "read", "--current-project", "--global", "--request", prefRead}, "INVALID_SCOPE"},
		{"preference wrong global scope", []string{"preference", "declare", "--global", "--request", preference}, "INVALID_SCOPE"},
		{"preference foreign project", []string{"preference", "delete", "--current-project", "--request", prefDelete}, "INVALID_SCOPE"},
		{"preference rejects declaration as read", []string{"preference", "read", "--project", "A", "--request", preference}, "INVALID_REQUEST"},
		{"preference write checks pin", []string{"preference", "declare", "--current-project", "--request", preference, "--database-id", "original"}, "DATABASE_MISMATCH"},
		{"preference global read checks pin", []string{"preference", "read", "--global", "--request", prefRead, "--database-id", "original"}, "DATABASE_MISMATCH"},
		{"preference null is not a query", []string{"advise", "--project", "B", "--task", prefNull}, "INVALID_REQUEST"},
		{"procedure parameters reject null", []string{"advise", "--project", "B", "--task", procNull}, "INVALID_REQUEST"},
		{"procedure parameters reject arrays", []string{"advise", "--project", "B", "--task", procArray}, "INVALID_REQUEST"},
		{"bundle missing episode", []string{"learning", "prepare"}, "INVALID_REQUEST"},
		{"base missing revision", []string{"learning", "prepare", "--experience", "e", "--knowledge", "k"}, "INVALID_REQUEST"},
		{"revision missing family", []string{"learning", "prepare", "--experience", "e", "--expected-revision", "1"}, "INVALID_REQUEST"},
		{"revision foreign project", []string{"knowledge", "revise", "--current-project", "--request", revision}, "INVALID_SCOPE"},
		{"conflict foreign project", []string{"knowledge", "reconcile", "--project", "A", "--request", conflict}, "INVALID_SCOPE"},
		{"conflict pinned database absent", []string{"knowledge", "reconcile", "--project", "B", "--request", conflict, "--database-id", "original"}, "DATABASE_MISMATCH"},
		{"restore missing target", []string{"knowledge", "prepare-restore", "--id", "family", "--expected-revision", "2"}, "INVALID_REQUEST"},
		{"restore target is current", []string{"knowledge", "prepare-restore", "--id", "family", "--expected-revision", "1", "--revert-revision", "1"}, "INVALID_REQUEST"},
		{"revision pinned database absent", []string{"knowledge", "revise", "--project", "B", "--request", revision, "--database-id", "original"}, "DATABASE_MISMATCH"},
		{"preview foreign project", []string{"knowledge", "preview-publication", "--project", "A", "--request", preview}, "INVALID_SCOPE"},
		{"preview rejects write fields", []string{"knowledge", "preview-publication", "--project", "B", "--request", publish}, "INVALID_REQUEST"},
		{"publication needs approval", []string{"knowledge", "publish", "--project", "B", "--request", publish}, "INVALID_REQUEST"},
		{"publication false approval", []string{"knowledge", "publish", "--project", "B", "--request", publish, "--approve=false"}, "INVALID_REQUEST"},
		{"publication requires saved preview snapshot", []string{"knowledge", "publish", "--project", "B", "--request", preview, "--approve"}, "INVALID_REQUEST"},
		{"publication checks database identity", []string{"knowledge", "publish", "--project", "B", "--request", publish, "--approve", "--database-id", "original"}, "DATABASE_MISMATCH"},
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

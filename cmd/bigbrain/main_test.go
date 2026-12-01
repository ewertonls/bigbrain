package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestDBPathBeforeFirstWrite(t *testing.T) {
	data := t.TempDir()
	t.Chdir(data)
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(data, "bigbrain")
	file := filepath.Join(dir, "memory.lbug")
	var stdout, stderr bytes.Buffer
	if err := run([]string{"db-path", "--project", "orbit"}, &stdout, &stderr); err != nil || stdout.String() != file+"\n" {
		t.Fatalf("db-path returned %q, %v", &stdout, err)
	}
	stdout.Reset()
	if err := run([]string{"--json", "db-path", "--global"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Version int              `json:"version"`
		Result  databaseLocation `json:"result"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Version != protocol.Version || reply.Result != (databaseLocation{"global", dir, file}) {
		t.Fatalf("unexpected location: %+v", reply)
	}
	for _, tc := range []struct {
		flags []string
		code  string
	}{
		{nil, "PROJECT_UNAVAILABLE"},
		{[]string{"--project", "orbit", "--global"}, "INVALID_SCOPE"},
		{[]string{"--project="}, "INVALID_SCOPE"},
	} {
		_, err := execute(append([]string{"db-path"}, tc.flags...), &options{})
		var scopeErr *protocol.Error
		if !errors.As(err, &scopeErr) || scopeErr.Code != tc.code {
			t.Fatalf("expected %s for %v, got %v", tc.code, tc.flags, err)
		}
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("db-path should leave the database directory absent, got %v", err)
	}
}

func TestDirectoryProjectsWithoutGitExecutable(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	t.Chdir(root)
	for range 2 {
		if _, err := initProject("parent"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := initProject("other"); err == nil {
		t.Fatal("init replaced an existing project")
	}
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(child)
	if scope, err := configuredProjectScope(); err != nil || scope != "project:parent" {
		t.Fatalf("inherited scope = %q, err = %v", scope, err)
	}
	if _, err := initProject("child"); err != nil {
		t.Fatal(err)
	}
	if scope, err := configuredProjectScope(); err != nil || scope != "project:child" {
		t.Fatalf("nested scope = %q, err = %v", scope, err)
	}
	if err := os.WriteFile(localProjectFile, []byte("bad id\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := configuredProjectScope()
	var problem *protocol.Error
	if !errors.As(err, &problem) || problem.Code != "PROJECT_CONFIG_ERROR" {
		t.Fatalf("invalid nested project file: got %v", err)
	}
}

func TestCommandHelp(t *testing.T) {
	for _, args := range [][]string{
		{"query", "-h"}, {"query", "--help"}, {"help", "query"},
		{"--json", "query", "-h"}, {"help", "query", "--json"},
	} {
		var stdout, stderr bytes.Buffer
		if err := run(args, &stdout, &stderr); err != nil || stderr.Len() != 0 {
			t.Fatalf("%v: %v, stderr %q", args, err, &stderr)
		}
		help := stdout.String()
		if strings.HasPrefix(help, "{") {
			var response protocol.Response
			if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(response.Result, &help); err != nil {
				t.Fatal(err)
			}
		}
		if !strings.HasPrefix(help, "Usage: bigbrain query ") || !strings.Contains(help, "-limit int") ||
			!strings.Contains(help, "(default 10)") || !strings.Contains(help, "-max-depth") ||
			!strings.Contains(help, "-max-neighbors") || strings.Contains(help, "-weight") {
			t.Fatalf("%v printed unexpected query help:\n%s", args, help)
		}
	}
}

func TestLinkConfidenceFlag(t *testing.T) {
	for input, want := range map[string]*float64{"": nil, "0": new(0.0), "0.25": new(0.25)} {
		var request protocol.LinkRequest
		flags := newFlags("link")
		linkFlags(flags, &request)
		args := []string{"--weight", "2"}
		if input != "" {
			args = append(args, "--confidence", input)
		}
		if err := flags.Parse(args); err != nil {
			t.Fatal(err)
		}
		if request.Weight != 2 || !reflect.DeepEqual(request.Confidence, want) {
			t.Fatalf("parsing %v produced %+v", args, request)
		}
	}
}

func TestConsolidateFlags(t *testing.T) {
	var r protocol.ConsolidateRequest
	flags := newFlags("consolidate")
	consolidateFlags(flags, &r)
	if err := flags.Parse([]string{"--key", "lesson", "--evidence", "a", "--evidence", "b",
		"--text", "retry", "--applies-when", "quota resets", "--rationale", "two trials", "--producer", "agent", "--source", "review"}); err != nil {
		t.Fatal(err)
	}
	want := protocol.ConsolidateRequest{Key: "lesson", EvidenceIDs: []string{"a", "b"},
		ExternalProposal: &protocol.ExternalProposal{Text: "retry", AppliesWhen: "quota resets", Rationale: "two trials", Producer: "agent", Source: "review"}}
	if !reflect.DeepEqual(r, want) {
		t.Fatalf("parsed request = %+v, want %+v", r, want)
	}
}

func TestJSONOutputWithHelpAndInvalidFlags(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		json     bool
		wantCode string
	}{
		{"help command", []string{"help", "--json"}, true, ""},
		{"help flag", []string{"status", "--help", "--json"}, true, ""},
		{"model help", []string{"help", "model", "install", "--json"}, true, ""},
		{"model ID required", []string{"model", "install", "--json"}, true, "INVALID_REQUEST"},
		{"unknown model", []string{"model", "install", "../outside", "--json"}, true, "MODEL_INSTALL_FAILED"},
		{"model list takes no ID", []string{"model", "list", "extra", "--json"}, true, "INVALID_REQUEST"},
		{"trailing JSON disabled", []string{"--json", "model", "install", "unknown", "--json=false"}, false, ""},
		{"import needs a directory", []string{"import", "--global", "--json"}, true, "INVALID_REQUEST"},
		{"import takes one directory", []string{"import", "docs", "more", "--json"}, true, "INVALID_REQUEST"},
		{"import scopes conflict across directory", []string{"import", "--project", "A", "docs", "--global", "--json"}, true, "INVALID_SCOPE"},
		{"consolidation is project-local", []string{"consolidate", "--global", "--key", "draft", "--evidence", "a", "--json"}, true, "INVALID_SCOPE"},
		{"empty external draft", []string{"consolidate", "--db", "/dev/null", "--project", "A", "--key", "draft", "--evidence", "a", "--text", "", "--json"}, true, "INVALID_REQUEST"},
		{"JSON after invalid value", []string{"query", "--limit", "many", "--json=T"}, true, "INVALID_REQUEST"},
		{"graph depth on lookup", []string{"query", "--global", "--id", "a", "--max-depth", "1", "--json"}, true, "INVALID_REQUEST"},
		{"graph neighbors on text mode", []string{"query", "--global", "--text", "a", "--mode", "text", "--max-neighbors", "1", "--json"}, true, "INVALID_REQUEST"},
		{"explicitly disabled", []string{"--json", "query", "--limit", "many", "--json=false"}, false, ""},
		{"flag value is text", []string{"record", "--unknown", "--text", "--json"}, false, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := run(test.args, &stdout, &stderr)
			if !test.json {
				if err == nil || stdout.Len() != 0 || stderr.Len() == 0 {
					t.Fatalf("expected a text error, got stdout %q, stderr %q, err %v", &stdout, &stderr, err)
				}
				return
			}
			var response protocol.Response
			if decodeErr := json.Unmarshal(stdout.Bytes(), &response); decodeErr != nil {
				t.Fatalf("expected one JSON response, got %q: %v", &stdout, decodeErr)
			}
			if response.Version != protocol.Version || stderr.Len() != 0 {
				t.Fatalf("unexpected version or stderr: %+v, %q", response, &stderr)
			}
			if test.wantCode == "" {
				if err != nil || response.Error != nil || len(response.Result) == 0 {
					t.Fatalf("expected help, got %+v, err %v", response, err)
				}
			} else if err == nil || response.Error == nil || response.Error.Code != test.wantCode || response.Result != nil {
				t.Fatalf("expected %s, got %+v, err %v", test.wantCode, response, err)
			}
		})
	}
}

func TestOfflineModelCatalog(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", root)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	pins := map[string]struct {
		repo, revision string
		bytes          int64
		cutoff         float64
	}{
		"blink-multilingual": {"minishlab/blink-multilingual-64M-int8", "de97a396996d93b039aa48463ab34f5459657529", 71417492, 0.15},
		"blink-english":      {"minishlab/blink-8M-int8", "77b76fc18377f652b55eced0e361fe17f72ea71d", 8398789, 0.20},
		"blink-code":         {"minishlab/blink-code-16M-int8", "fab6ed20c9564d7c2b285cabcb977b21544bcd2c", 17565398, 0.20},
	}
	for _, tc := range []struct {
		args []string
		ids  []string
	}{
		{[]string{"model", "search", "PoRTugUese", "--json"}, []string{"blink-multilingual"}},
		{[]string{"model", "--json", "search", "minishlab/blink-multilingual-64M-int8"}, []string{"blink-multilingual"}},
		{[]string{"model", "--json", "search", "minishlab/blink-8M-int8"}, []string{"blink-english"}},
		{[]string{"model", "--json", "search", "minishlab/blink-code-16M-int8"}, []string{"blink-code"}},
		{[]string{"model", "search", "code", "--json"}, []string{"blink-code"}},
		{[]string{"model", "search", "English", "--json"}, []string{"blink-english", "blink-multilingual"}},
		{[]string{"--json", "model", "search", "unlisted-model"}, nil},
		{[]string{"model", "list", "--json"}, nil},
	} {
		var stdout, stderr bytes.Buffer
		if err := run(tc.args, &stdout, &stderr); err != nil || stderr.Len() != 0 {
			t.Fatalf("%v: %v, stderr %q", tc.args, err, &stderr)
		}
		var reply struct {
			Version int
			Result  []modelcatalog.Model
		}
		if err := json.Unmarshal(stdout.Bytes(), &reply); err != nil || reply.Version != protocol.Version ||
			reply.Result == nil {
			t.Fatalf("%v: %s, %v", tc.args, &stdout, err)
		}
		var ids []string
		for _, m := range reply.Result {
			ids = append(ids, m.ID)
			pin := pins[m.ID]
			if m.Publisher != "minishlab" || m.Repo != pin.repo || m.Revision != pin.revision || !strings.Contains(m.ModelCard, m.Revision) ||
				m.Purpose == "" || m.Languages == "" || m.DType != "int8" || m.Dimensions != 256 || m.Bytes != pin.bytes ||
				m.DefaultMinCosine != pin.cutoff || m.Installed {
				t.Fatalf("wrong catalog entry: %+v", m)
			}
		}
		slices.Sort(ids)
		if !slices.Equal(ids, tc.ids) {
			t.Fatalf("%v: got %v, want %v", tc.args, ids, tc.ids)
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("catalog read created local state: %v, %v", entries, err)
	}
}

func TestModelStoreDirectoryError(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	var stdout, stderr bytes.Buffer
	err := run([]string{"model", "list", "--db", t.TempDir(), "--json"}, &stdout, &stderr)
	var reply protocol.Response
	if decodeErr := json.Unmarshal(stdout.Bytes(), &reply); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if err == nil || reply.Error == nil || reply.Error.Code != "MODEL_STORE_ERROR" ||
		!strings.Contains(reply.Error.Message, "XDG_DATA_HOME") || strings.Contains(reply.Error.Message, "--db") {
		t.Fatalf("unexpected directory error: %s, %v", stdout.String(), err)
	}
}

func TestModelListWithOnlyDataHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "relative")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	if err := run([]string{"model", "list"}, &stdout, &stderr); err != nil || stdout.String() != "No verified models installed.\n" {
		t.Fatalf("model list: %s, %v", &stdout, err)
	}
}

func TestGlobalWeightReviewRejectsProjectSelectionOutsideGit(t *testing.T) {
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	err := run([]string{"review-weight", "--current-project", "--json"}, &stdout, &stderr)
	var response protocol.Response
	if jsonErr := json.Unmarshal(stdout.Bytes(), &response); jsonErr != nil {
		t.Fatal(jsonErr)
	}
	if err == nil || response.Error == nil || response.Error.Code != "INVALID_SCOPE" || stderr.Len() != 0 {
		t.Fatalf("expected a JSON scope error, got %+v, err %v, stderr %q", response, err, &stderr)
	}
}

func TestSkillExportEntryPoints(t *testing.T) {
	for _, cmd := range [][]string{{"help", "skill"}, {"skill", "--help"}, {"help", "skill", "export"}, {"--json", "skill", "export", "--help"}} {
		var out, stderr bytes.Buffer
		if err := run(cmd, &out, &stderr); err != nil || !strings.Contains(out.String(), "skill export") {
			t.Fatalf("%v: %s, %v", cmd, out.String(), err)
		}
	}
	t.Chdir(t.TempDir())
	task := `{"scope":"project:S","include_global":false,"task_id":"t","goal":"verify","context":{},"context_origins":{},"max_content_bytes":8192,"max_items":1,"procedure_parameters":{}}`
	if err := os.WriteFile("task.json", []byte(task), 0600); err != nil {
		t.Fatal(err)
	}
	base := []string{"--db", "absent", "skill", "export", "--id", "family", "--revision", "1", "--task", "task.json", "--output", ".", "--visibility", "local"}
	for _, tc := range []struct {
		flags []string
		code  string
	}{
		{nil, "INVALID_SCOPE"}, {[]string{"--project", "Elsewhere"}, "INVALID_SCOPE"}, {[]string{"--project", "S", "--visibility", "portable"}, "INVALID_SCOPE"},
		{[]string{"--project", "S", "--revision", "0"}, "INVALID_REQUEST"}, {[]string{"--project", "S", "--visibility", "auto"}, "INVALID_REQUEST"},
		{[]string{"--project", "S", "--output", "one/../outside"}, "INVALID_REQUEST"}, {[]string{"--project", "S", "--output", "absent/output"}, "INVALID_REQUEST"},
	} {
		_, err := execute(append(slices.Clone(base), tc.flags...), &options{})
		var p *protocol.Error
		if !errors.As(err, &p) || p.Code != tc.code {
			t.Errorf("%v: got %v, want %s", tc.flags, err, tc.code)
		}
	}
	if _, err := os.Stat("absent"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a rejected export created the database: %v", err)
	}
}

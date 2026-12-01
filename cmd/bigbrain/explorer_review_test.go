package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestReviewBatchValidatesEachSelectionAndUsesNegotiatedOperations(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", t.TempDir())
	if _, err := initProject("A"); err != nil {
		t.Fatal(err)
	}
	v := viewer{workspace: pluginOptions{cwd: dir, session: "session"}, db: filepath.Join(dir, "db"), learningReview: true}
	if err := v.checkBinding(t.Context()); err != nil {
		t.Fatal(err)
	}
	marshal := func(v any) json.RawMessage {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	review := protocol.ReviewAttribution{Reviewer: "human", PolicyVersion: "v1", ReviewedAt: "2026-12-01T01:00:00Z"}
	hash := strings.Repeat("c", 64)
	qualify := protocol.KnowledgeQualifyRequest{Scope: "project:A", Key: "frozen-key", ProposalID: "p", SourceSnapshot: hash, Decision: "accept", Rationale: "Verified.", ReviewAttribution: review}
	prop := "p"
	old := protocol.KnowledgeReviseRequest{Scope: "project:A", Key: "amend", KnowledgeID: "k", ExpectedRevision: 9007199254740993, ProposalID: &prop, SourceSnapshot: hash, Review: review}
	publish := protocol.KnowledgePublishRequest{Scope: "project:A", Key: "publish", KnowledgeID: "k", ExpectedRevision: 1, SourceSnapshot: hash,
		PublicFields: protocol.PublicKnowledgeFields{KnowledgeKind: "warning", Statement: "Check installation.", AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{},
			VerificationRecipe: []string{"Run the check."}, ApprovedSource: "Public log", Review: review}}
	yes := true
	var items []json.RawMessage
	add := func(id, op string, req any, approve *bool) {
		items = append(items, marshal(reviewItem{ID: id, Operation: op, RequestJSON: string(marshal(req)), Approve: approve}))
	}
	add("accepted", "qualify", qualify, nil)
	add("outdated", "revise", old, nil)
	add("no approval", "publish", publish, nil)
	add("public warning", "publish", publish, &yes)
	foreign := qualify
	foreign.Scope = "project:B"
	add("foreign", "qualify", foreign, nil)
	publish.PublicFields.KnowledgeKind = "procedure"
	publish.PublicFields.Procedure = &protocol.Procedure{Parameters: []protocol.ProcedureParameter{}, Steps: []protocol.ProcedureStep{{Action: "Test.", ExpectedObservation: "Clean.", StopWhen: "Output differs.", OnFailure: "Record it."}}, SourceExample: "Verified a clean release.", ExitChecks: []string{"Confirm test."}}
	add("public procedure", "publish", publish, &yes)
	add("repeated", "qualify", qualify, nil)
	add("repeated", "qualify", qualify, nil)
	items = append(items, json.RawMessage(`{"id":"invalid row","operation":"revise","operation":"publish","request_json":"{}"}`))
	add("replayed", "qualify", qualify, nil)
	add("unknown", "remove", qualify, nil)
	wantOps := []string{"knowledge-qualify-v1", "knowledge-revise-v1", "knowledge-publish-v1", "procedure-publish-v1", "knowledge-qualify-v1"}
	var gotOps []string
	out := v.submitReviewItems(t.Context(), "project:A", items, func(ctx context.Context, op string, req, result any) error {
		gotOps = append(gotOps, op)
		switch typed := req.(type) {
		case *protocol.KnowledgeReviseRequest:
			if typed.ExpectedRevision != old.ExpectedRevision {
				t.Fatal("review ordinal lost precision")
			}
			return protocol.NewError("STALE_REVISION", "another reviewer advanced the head")
		case *protocol.KnowledgeQualifyRequest:
			if *typed != qualify {
				t.Fatal("modified frozen request")
			}
		}
		if op == "procedure-publish-v1" {
			return protocol.NewError("UNSUPPORTED_CAPABILITY", "old peer")
		}
		*result.(*protocol.WriteResult) = protocol.WriteResult{ID: "receipt", Replayed: len(gotOps) > 4}
		return nil
	})
	if !reflect.DeepEqual(gotOps, wantOps) {
		t.Fatalf("dispatched %v, want %v", gotOps, wantOps)
	}
	wantCodes := []string{"", "STALE_REVISION", "REVIEW_REQUIRED", "", "INVALID_SCOPE", "UNSUPPORTED_CAPABILITY", "INVALID_REQUEST", "INVALID_REQUEST", "INVALID_REQUEST", "", "INVALID_REQUEST"}
	for i, row := range out.Items {
		var label struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(items[i], &label); err != nil {
			t.Fatal(err)
		}
		if row.ID != label.ID {
			t.Fatalf("result %d lost selection label %+v", i, row)
		}
		if wantCodes[i] == "" {
			if row.Error != nil || row.Result == nil || row.Result.ID != "receipt" || row.Result.Replayed != (i == 9) {
				t.Fatalf("row %d: %+v", i, row)
			}
		} else if row.Result != nil || row.Error == nil || row.Error.Code != wantCodes[i] {
			t.Fatalf("row %d: %+v error %v", i, row, row.Error)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, localProjectFile), []byte("B\n"), 0600); err != nil {
		t.Fatal(err)
	}
	expired := v.submitReviewItems(t.Context(), "project:A", items[:1], func(context.Context, string, any, any) error { t.Fatal("write after binding changed"); return nil })
	if expired.Items[0].Error == nil {
		t.Fatal("changed project remained writable")
	}
}

func TestReviewBatchFraming(t *testing.T) {
	const header = `"scope":"project:A","session_id":"test","database_id":"db"`
	many := strings.Repeat(`{},`, 16) + `{}`
	for _, s := range []string{
		`{` + header + `,"items":[]}`, `{` + header + `,"items":[{}],"items":[{}]}`, `{` + header + `,"items":[{}],"extra":2}`,
		`{` + header + `,"items":[` + many + `]}`, `{` + header + `,"items":[{}]}{}`, `{` + header + `,"items":999}`, `{"scope":"project:A","items":[{}]}`,
		strings.Repeat(" ", reviewEnvelopeBytes+1),
	} {
		if _, _, err := decodeReviewBatch(strings.NewReader(s)); err == nil {
			t.Fatalf("accepted %.100s", s)
		}
	}
	large := strings.Repeat("x", protocol.MaxLearningBytes+4)
	q, items, err := decodeReviewBatch(strings.NewReader(`{` + header + `,"items":[{"id":"one","operation":"qualify","request_json":"` + large + `"},null]}`))
	if err != nil || q.Scope != "project:A" || len(items) != 2 {
		t.Fatalf("valid envelope %v %v", q, err)
	}
	var item reviewItem
	if err := protocol.DecodeLearningEnvelope(strings.NewReader(string(items[0])), &item, reviewEnvelopeBytes); err != nil {
		t.Fatal(err)
	}
	if _, _, err := item.savedRequest(q.Scope); err == nil {
		t.Fatal("oversized native request accepted")
	}
}

func TestReviewRevisionDecimal(t *testing.T) {
	const prefix = `{"scope":"project:A","include_global":false,"knowledge_id":"f",`
	check := func(input string) (protocol.KnowledgeReadRequest, error) {
		var q explorerRevisionRequest
		if err := protocol.DecodeLearningRequest(strings.NewReader(prefix+input+"}"), &q); err != nil {
			return protocol.KnowledgeReadRequest{}, err
		}
		return q.exactRead()
	}
	r, err := check(`"revision_text":"9223372036854775807"`)
	if err != nil || r.Revision == nil || *r.Revision != 9223372036854775807 {
		t.Fatalf("exact revision: %+v, %v", r, err)
	}
	for _, bad := range []string{`"revision_text":"9223372036854775808"`, `"revision_text":"02"`, `"revision_text":"+2"`, `"revision_text":"0"`, `"revision":1,"revision_text":"2"`, `"revision":null`} {
		if _, err := check(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
func TestReviewAccessRequiresPinnedSessionAndDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", t.TempDir())
	if _, err := initProject("A"); err != nil {
		t.Fatal(err)
	}
	v := viewer{workspace: pluginOptions{cwd: dir, session: "S"}, db: filepath.Join(dir, "absent")}
	b, err := v.currentBinding(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	input := `{"scope":"project:A","session_id":"S","database_id":"x","items":[{"id":"one","operation":"qualify","request_json":"{}"}]}`
	expect := func(input, code string) {
		_, err := v.explorerReview(t.Context(), "review_batch", strings.NewReader(input))
		var p *protocol.Error
		if !errors.As(err, &p) || p.Code != code {
			t.Fatalf("got %v, want %s", err, code)
		}
	}
	expect(input, "REVIEW_REQUIRED")
	v.learningReview = true
	for _, denied := range []binding{{Scope: b.Scope}, {Scope: "global", Session: "S"}, {Scope: b.Scope, Session: "S", ModelsOnly: true}} {
		if v.reviewWritable(denied) {
			t.Fatalf("unexpected write binding: %v", denied)
		}
	}
	expect(strings.Replace(input, `"S"`, `"T"`, 1), "SESSION_MISMATCH")
	expect(strings.Replace(input, "project:A", "project:B", 1), "INVALID_SCOPE")
	expect(input, "DATABASE_MISMATCH")
	if _, err := os.Stat(v.db); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("refusal opened database: %v", err)
	}
}

func TestReviewIdentityWhenDatabaseDirectoryIsReplaced(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("PATH", t.TempDir())
	if _, err := initProject("A"); err != nil {
		t.Fatal(err)
	}
	v := viewer{workspace: pluginOptions{cwd: root, session: "S"}, db: filepath.Join(root, "db"), learningReview: true}
	if err := v.checkBinding(t.Context()); err != nil {
		t.Fatal(err)
	}
	makeDatabase := func() string {
		if err := os.Mkdir(v.db, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(daemon.DatabaseFile(v.db), nil, 0600); err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(v.db)
		if err != nil {
			t.Fatal(err)
		}
		stat := st.Sys().(*syscall.Stat_t)
		digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)))
		id := hex.EncodeToString(digest[:16])
		if err := daemon.CheckDatabaseIdentity(v.db, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	original := makeDatabase()
	if err := v.confirmReviewDatabase(original); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(v.db, filepath.Join(root, "original")); err != nil {
		t.Fatal(err)
	}
	replacement := makeDatabase()
	if replacement == original {
		t.Fatal("fixture reused the live directory identity")
	}
	for _, snapshot := range []string{original, replacement} {
		_, err := v.reviewClient(t.Context(), snapshot)
		var p *protocol.Error
		if !errors.As(err, &p) || p.Code != "DATABASE_MISMATCH" {
			t.Fatalf("replacement accepted for %q: %v", snapshot, err)
		}
	}
	if err := v.confirmReviewDatabase(replacement); err == nil {
		t.Fatal("a later status replaced the first verified database")
	}
	for _, name := range []string{"daemon.lock", "daemon-instance.json"} {
		if _, err := os.Stat(filepath.Join(v.db, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("started a daemon on the replaced database: %v", err)
		}
	}
}

package daemon

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
	"github.com/ewertonls/bigbrain/internal/store"
)

// Use discovery over the selected Unix socket, including its on-disk identity.
func capabilityPeer(t *testing.T, handler func(*serverState) http.Handler) target {
	t.Helper()
	db, err := databaseTarget(filepath.Join(t.TempDir(), "db"), true)
	if err != nil {
		t.Fatal(err)
	}
	state := &serverState{database: &store.Store{}, identity: protocol.StatusResult{
		Running: true, DatabaseID: db.id, InstanceID: "first", PID: os.Getpid(), State: "running",
	}}
	if err := writeInstance(db, state.identity); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", db.socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler(state)}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	return db
}

func connectCapabilityPeer(t *testing.T, db target) *Client {
	t.Helper()
	client, err := Connect(t.Context(), db.dir, false)
	if err != nil || client == nil {
		t.Fatalf("discover: client %v, error %v", client, err)
	}
	return client
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	var p *protocol.Error
	if !errors.As(err, &p) || p.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}

func TestUnavailableCapabilityNeverPosts(t *testing.T) {
	for _, tc := range []struct {
		name string
		caps *protocol.Capabilities
	}{
		{"legacy", nil},
		{"missing write list", &protocol.Capabilities{Read: []string{"task-advice-v1"}}},
		{"wrong class", &protocol.Capabilities{Read: []string{"experience-start-v1"}}},
		{"missing operation", &protocol.Capabilities{Write: []string{"attempt-record-v1"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts atomic.Int32
			db := capabilityPeer(t, func(s *serverState) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method == "GET" && r.URL.Path == "/status" {
						status := s.identity
						status.Capabilities = tc.caps
						respond(w, status, nil)
						return
					}
					posts.Add(1)
					if r.URL.Path != "/v1/record" {
						t.Errorf("sent unadvertised request to %s", r.URL.Path)
					}
					respond(w, protocol.WriteResult{ID: "old"}, nil)
				})
			})
			client := connectCapabilityPeer(t, db)
			requireCode(t, client.Call(t.Context(), "application-transfer-record-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
			requireCode(t, client.Call(t.Context(), "task-transfer-advice-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
			requireCode(t, client.Call(t.Context(), "knowledge-revise-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
			requireCode(t, client.Call(t.Context(), "knowledge-reconcile-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
			requireCode(t, client.Call(t.Context(), "knowledge-notices-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
			requireCode(t, client.Call(t.Context(), "knowledge-restore-prepare-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
			requireCode(t, client.Call(t.Context(), "knowledge-publication-preview-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
			requireCode(t, client.Call(t.Context(), "knowledge-publish-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
			for _, op := range []string{"experience-list-v1", "experience-inspect-v1", "evidence-read-v1", "skill-draft-v1", "procedure-publish-v1", "procedure-publication-preview-v1"} {
				requireCode(t, client.Call(t.Context(), op, nil, nil), "UNSUPPORTED_CAPABILITY")
			}
			for _, op := range []string{"preference-declare-v1", "preference-read-v1", "preference-delete-v1", "task-preference-advice-v1", "procedure-submit-v1", "task-procedure-advice-v1", "knowledge-read-structured-v1"} {
				requireCode(t, client.Call(t.Context(), op, nil, nil), "UNSUPPORTED_CAPABILITY")
			}
			err := client.Call(t.Context(), "experience-start-v1", nil, nil)
			requireCode(t, err, "UNSUPPORTED_CAPABILITY")
			if !strings.Contains(err.Error(), "experience-start-v1") || !strings.Contains(err.Error(), "restart") || posts.Load() != 0 {
				t.Fatalf("unavailable operation: %v, posts %d", err, posts.Load())
			}
			requireCode(t, client.Call(t.Context(), "experience-start-v1?ignored", nil, nil), "INVALID_REQUEST")
			var result protocol.WriteResult
			if err := client.Call(t.Context(), "record", protocol.RecordRequest{Scope: "global", Key: "k", Text: "T", Source: "S"}, &result); err != nil || result.ID != "old" || posts.Load() != 1 {
				t.Fatalf("legacy operation: %+v, error %v, posts %d", result, err, posts.Load())
			}
		})
	}
}

func TestLearningRouteNegotiation(t *testing.T) {
	var writes atomic.Int32
	db := capabilityPeer(t, func(s *serverState) http.Handler {
		handler := operation(s, func(r protocol.ModelStatusRequest) (string, error) {
			writes.Add(1)
			return r.Scope, nil
		})
		return s.routesWithLearning(learningRoute{"task-advice-v1", handler}, learningRoute{"experience-start-v1", handler},
			learningRoute{"experience-read-v1", handler})
	})
	client := connectCapabilityPeer(t, db)
	caps := client.Status().Capabilities
	if caps == nil || !slices.Equal(caps.Read, []string{"experience-read-v1", "task-advice-v1"}) || !slices.Equal(caps.Write, []string{"experience-start-v1"}) {
		t.Fatalf("unexpected capabilities %v", caps)
	}
	caps.Write[0] = "knowledge-delete-v1"
	requireCode(t, client.Call(t.Context(), "knowledge-delete-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
	for _, op := range []string{"task-advice-v1", "experience-start-v1"} {
		var result string
		if err := client.Call(t.Context(), op, protocol.ModelStatusRequest{Scope: "global"}, &result); err != nil || result != "global" {
			t.Fatalf("negotiated %s: result %q, error %v", op, result, err)
		}
	}
	for _, malformed := range []string{`{"scope":"global","scope":"global"}`, `{"Scope":"global"}`, `{"scope":"global","extra":true}`} {
		err := client.Call(t.Context(), "experience-start-v1", json.RawMessage(malformed), nil)
		requireCode(t, err, "INVALID_REQUEST")
	}
	if calls := writes.Load(); calls != 2 {
		t.Fatalf("%d valid executions, want 2", calls)
	}
}

func TestOldStatusReaderAgainstNewDaemon(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	db := capabilityPeer(t, (*serverState).routes)
	client := connectCapabilityPeer(t, db)
	// The pre-extension v1 status shape ignores additive result fields.
	var old struct {
		Running    bool   `json:"running"`
		DatabaseID string `json:"database_id"`
		InstanceID string `json:"instance_id"`
		PID        int    `json:"pid"`
		State      string `json:"state"`
	}
	if err := client.request(t.Context(), http.MethodGet, "/status", nil, &old); err != nil || old.DatabaseID != db.id || old.InstanceID != "first" || old.PID != os.Getpid() || old.State != "running" || !old.Running {
		t.Fatalf("legacy status: %+v, error %v", old, err)
	}
	caps := client.Status().Capabilities
	if caps == nil || caps.Read == nil || caps.Write == nil {
		t.Fatalf("new status must return both arrays: %+v", caps)
	}
	if !slices.Contains(caps.Write, "knowledge-revise-v1") || slices.Contains(caps.Read, "knowledge-revise-v1") {
		t.Fatalf("expected guarded revisions in write capabilities: %+v", caps)
	}
	if !slices.Contains(caps.Read, "task-transfer-advice-v1") || !slices.Contains(caps.Write, "application-transfer-record-v1") {
		t.Fatalf("missing negotiated transfer operations: %+v", caps)
	}
	for _, op := range []string{"task-preference-advice-v1", "preference-read-v1", "task-procedure-advice-v1", "knowledge-read-structured-v1", "experience-list-v1", "experience-inspect-v1", "evidence-read-v1", "procedure-publication-preview-v1", "skill-draft-v1"} {
		if !slices.Contains(caps.Read, op) || slices.Contains(caps.Write, op) {
			t.Fatalf("expected %s as a read capability: %+v", op, caps)
		}
	}
	for _, op := range []string{"preference-declare-v1", "preference-delete-v1", "procedure-submit-v1", "procedure-publish-v1"} {
		if !slices.Contains(caps.Write, op) || slices.Contains(caps.Read, op) {
			t.Fatalf("expected %s as a write capability: %+v", op, caps)
		}
	}
	// Both previous advice routes keep their exact wire shape, including strict rejection of new fields.
	const withPreference = `{"scope":"project:P","include_global":false,"task_id":"build","goal":"Build it","context":{},"context_origins":{},"max_content_bytes":8192,"max_items":1,"preference":{"user_id":"editor","topic":"language"}}`
	for _, op := range []string{"task-advice-v1", "task-transfer-advice-v1"} {
		err := client.request(t.Context(), http.MethodPost, "/v1/"+op, strings.NewReader(withPreference), nil)
		requireCode(t, err, "INVALID_REQUEST")
	}
	withProcedure := strings.TrimSuffix(withPreference, "}") + `,"procedure_parameters":{}}`
	for _, op := range []string{"task-advice-v1", "task-transfer-advice-v1", "task-preference-advice-v1"} {
		err := client.request(t.Context(), http.MethodPost, "/v1/"+op, strings.NewReader(withProcedure), nil)
		requireCode(t, err, "INVALID_REQUEST")
	}
	requireCode(t, client.request(t.Context(), http.MethodPost, "/v1/task-procedure-advice-v1", strings.NewReader(withPreference), nil), "INVALID_REQUEST")
	if !slices.Contains(caps.Read, "knowledge-notices-v1") || slices.Contains(caps.Write, "knowledge-notices-v1") {
		t.Fatalf("expected private publication notices in read capabilities: %+v", caps)
	}
	if !slices.Contains(caps.Write, "knowledge-reconcile-v1") || slices.Contains(caps.Read, "knowledge-reconcile-v1") {
		t.Fatalf("expected revision reconciliation in write capabilities: %+v", caps)
	}
	if !slices.Contains(caps.Read, "knowledge-restore-prepare-v1") || slices.Contains(caps.Write, "knowledge-restore-prepare-v1") {
		t.Fatalf("expected historical restore preparation in read capabilities: %+v", caps)
	}
	if !slices.Contains(caps.Read, "knowledge-publication-preview-v1") || slices.Contains(caps.Write, "knowledge-publication-preview-v1") ||
		!slices.Contains(caps.Write, "knowledge-publish-v1") || slices.Contains(caps.Read, "knowledge-publish-v1") {
		t.Fatalf("expected a publication preview read and a publication write: %+v", caps)
	}
	var model struct {
		State string `json:"state"`
	}
	err := client.request(t.Context(), http.MethodPost, "/v1/model-status", strings.NewReader(`{"scope":"global"}`), &model)
	if err != nil || model.State != "disabled" {
		t.Fatalf("legacy request on new daemon: %+v, error %v", model, err)
	}
}

func TestCapabilitiesRespectPeerIdentity(t *testing.T) {
	for _, tc := range []struct{ name, code string }{
		{"version", "VERSION_MISMATCH"}, {"database", "DATABASE_MISMATCH"}, {"instance", "INSTANCE_CHANGED"}, {"pid", "INSTANCE_CHANGED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := capabilityPeer(t, func(s *serverState) http.Handler {
				status := s.identity
				status.Capabilities = &protocol.Capabilities{Write: []string{"experience-start-v1"}}
				switch tc.name {
				case "version":
					return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
						_ = json.NewEncoder(w).Encode(map[string]any{"version": 2, "result": status})
					})
				case "database":
					status.DatabaseID = "other"
				case "instance":
					status.InstanceID = "other"
				case "pid":
					status.PID++
				}
				return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { respond(w, status, nil) })
			})
			_, err := Connect(t.Context(), db.dir, false)
			requireCode(t, err, tc.code)
		})
	}
}

func TestChangedInstanceRejectsNegotiatedWrite(t *testing.T) {
	db := capabilityPeer(t, func(first *serverState) http.Handler {
		next := &serverState{identity: first.identity}
		next.identity.InstanceID = "replacement"
		handler := func(s *serverState) http.Handler {
			return s.routesWithLearning(learningRoute{"experience-start-v1", operation(s, func(protocol.ModelStatusRequest) (string, error) {
				t.Error("operation reached replacement daemon")
				return "", nil
			})})
		}
		before, after := handler(first), handler(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				before.ServeHTTP(w, r)
			} else {
				after.ServeHTTP(w, r)
			}
		})
	})
	client := connectCapabilityPeer(t, db)
	err := client.Call(t.Context(), "experience-start-v1", protocol.ModelStatusRequest{Scope: "global"}, nil)
	requireCode(t, err, "INSTANCE_CHANGED")
}

func TestUnrecognizedCapabilityFailsClosed(t *testing.T) {
	client := &Client{status: protocol.StatusResult{Capabilities: &protocol.Capabilities{
		Read: []string{"new-feature-v1"}, Write: []string{"new-feature-v1"},
	}}}
	requireCode(t, client.Call(t.Context(), "new-feature-v1", nil, nil), "UNSUPPORTED_CAPABILITY")
}

func TestApplicationOutcomeRequiresApplicationSupport(t *testing.T) {
	client := &Client{status: protocol.StatusResult{Capabilities: &protocol.Capabilities{
		Write: []string{"outcome-assess-v1"},
	}}}
	report := protocol.OutcomeAssessRequest{TargetKind: "application"}
	for _, req := range []any{report, &report} {
		requireCode(t, client.Call(t.Context(), "outcome-assess-v1", req, nil), "UNSUPPORTED_CAPABILITY")
	}
}

func TestApplicationRoutesEnforceRequestedKnowledgeScope(t *testing.T) {
	db := capabilityPeer(t, (*serverState).routes)
	client := connectCapabilityPeer(t, db)
	request := protocol.ApplicationRecordRequest{Scope: "project:B", Key: "event", ApplicationID: "decision", ExperienceID: "episode", AttemptID: "attempt", KnowledgeID: "public", KnowledgeRevision: 1, State: "seen", ContextFingerprint: "packet", RecordedAt: "2026-12-01T01:00:00Z", TransitionReason: "Packet delivered"}
	requireCode(t, client.Call(t.Context(), "application-transfer-record-v1", request, nil), "INVALID_SCOPE")
	request.KnowledgeScope = "global"
	requireCode(t, client.Call(t.Context(), "application-record-v1", request, nil), "INVALID_SCOPE")
}

func TestSubmitRoutesEnforceCandidateKind(t *testing.T) {
	db := capabilityPeer(t, (*serverState).routes)
	client := connectCapabilityPeer(t, db)
	proposal := protocol.LearningSubmitRequest{Key: "k", ExperienceID: "e", KnowledgeProposal: protocol.KnowledgeProposal{
		Scope: "project:A", KnowledgeKind: "lesson", Statement: "Verify a clean package.",
		AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{},
		VerificationRecipe: []string{"Inspect the installed file."}, SupportingEvidenceIDs: []string{"support"}, ContraryEvidenceIDs: []string{},
		Rationale: "The build and installed paths differ.", Limitations: []string{"One package."},
		Producer: protocol.Producer{Agent: "author", Source: "task", PromptVersion: "1"}, SourceSnapshot: strings.Repeat("a", 64),
	}}
	if err := proposal.Validate(); err != nil {
		t.Fatal(err)
	}
	requireCode(t, client.Call(t.Context(), "procedure-submit-v1", proposal, nil), "INVALID_REQUEST")
	definition, err := os.ReadFile("../../docs/intelligence/contracts/examples/procedure.json")
	if err != nil {
		t.Fatal(err)
	}
	proposal.KnowledgeKind = "procedure"
	if err := json.Unmarshal(definition, &proposal.Procedure); err != nil {
		t.Fatal(err)
	}
	if err := proposal.Validate(); err != nil {
		t.Fatal(err)
	}
	requireCode(t, client.Call(t.Context(), "learning-submit-v1", proposal, nil), "INVALID_REQUEST")
}

func TestPublicationRoutesEnforceReviewedKind(t *testing.T) {
	db := capabilityPeer(t, (*serverState).routes)
	client := connectCapabilityPeer(t, db)
	definition, err := os.ReadFile("../../docs/intelligence/contracts/examples/procedure.json")
	if err != nil {
		t.Fatal(err)
	}
	var procedure protocol.Procedure
	if err := json.Unmarshal(definition, &procedure); err != nil {
		t.Fatal(err)
	}
	req := protocol.KnowledgePublishRequest{Scope: "project:A", Key: "publish", KnowledgeID: "family", ExpectedRevision: 1, SourceSnapshot: strings.Repeat("c", 64),
		PublicFields: protocol.PublicKnowledgeFields{Statement: "Verify startup.", ApprovedSource: "Package review",
			VerificationRecipe: []string{"Verify the binary exits successfully."}, AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{},
			Review: protocol.ReviewAttribution{Reviewer: "reviewer", PolicyVersion: "1", ReviewedAt: "2026-12-01T01:00:00Z"}}}
	for _, tc := range []struct {
		kind, preview, publish string
		procedure              *protocol.Procedure
	}{
		{"procedure", "knowledge-publication-preview-v1", "knowledge-publish-v1", &procedure},
		{"warning", "procedure-publication-preview-v1", "procedure-publish-v1", nil},
	} {
		req.PublicFields.KnowledgeKind, req.PublicFields.Procedure = tc.kind, tc.procedure
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
		requireCode(t, client.Call(t.Context(), tc.preview, req.PreviewRequest(), nil), "INVALID_REQUEST")
		requireCode(t, client.Call(t.Context(), tc.publish, req, nil), "INVALID_REQUEST")
	}
}

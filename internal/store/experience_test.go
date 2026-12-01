package store

import (
	"bytes"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func experienceFixture(ids ...string) protocol.ExperienceStartRequest {
	return protocol.ExperienceStartRequest{
		Scope: "project:A", Key: "episode-key", TaskID: "package-4", Goal: "Relocate the Talus package",
		Producer: protocol.Producer{Agent: "runner", PromptVersion: "v1", Source: "Operator request"},
		Context:  protocol.TaskContext{"build.linkage": "dynamic-native", "native_library.available": false},
		ContextOrigins: map[string]protocol.ContextOrigin{
			"build.linkage":            {Origin: "user_statement", Source: "Task description"},
			"native_library.available": {Origin: "tool_result", Source: "Loader trace"},
		},
		StartedAt: "2026-11-30T12:00:00-03:00", HostSessionID: new("host-session-4"),
		EvidenceIDs: append([]string{}, ids...),
	}
}

func TestExperienceCaptureReplayAndDeletion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	const scope = "project:A"
	legacy := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "v8-source", Text: "Initial check", Source: "Report"})
	lookup := func(term string) []protocol.Match {
		return queryForTest(t, db, protocol.QueryRequest{Scope: scope, Mode: "text", Text: term}).Matches
	}
	if got := lookup("Olivine"); len(got) != 0 {
		t.Fatalf("unexpected initial match: %+v", got)
	}
	evidence := protocol.EvidenceRecordRequest{Scope: scope, Key: "runner-key", Text: "Olivine loader reports missing library", Source: "Tool output", Origin: "tool_result", EvidenceGroupID: "run-4", ObservedAt: "2026-11-30T12:01:00-03:00", CheckReceipt: &protocol.CheckReceipt{ExecutionID: "exec-4", CheckDescription: "Run installed executable", ArtifactRef: "file:loader-log"}}
	ev, err := db.RecordEvidence(evidence)
	if err != nil || ev.Replayed {
		t.Fatalf("evidence: %+v, %v", ev, err)
	}
	if got := lookup("Olivine"); len(got) != 1 || got[0].ID != ev.ID {
		t.Fatalf("freshly indexed evidence: %+v", got)
	}
	args := map[string]any{"id": ev.ID}
	requireSpikeRows(t, db, "MATCH (m:Memory {id:$id}) RETURN m.evidence_origin,m.evidence_group_id,m.observed_at,m.check_receipt;", args, []any{"tool_result", "run-4", "2026-11-30T15:01:00Z", `{"artifact_ref":"file:loader-log","check_description":"Run installed executable","execution_id":"exec-4"}`})
	newRequest := experienceFixture(ev.ID, legacy.ID)
	ep, err := db.StartExperience(newRequest)
	if err != nil || ep.ID == "" || ep.Replayed {
		t.Fatalf("start: %+v, %v", ep, err)
	}
	if got := lookup("Talus"); len(got) != 1 || got[0].ID != ep.ID || got[0].Type != "episodic" {
		t.Fatalf("indexed anchor: %+v", got)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	evidence.ObservedAt = "2026-11-30T15:01:00Z"
	if r, err := db.RecordEvidence(evidence); err != nil || r != (protocol.WriteResult{ID: ev.ID, Replayed: true}) {
		t.Fatalf("evidence replay: %+v, %v", r, err)
	}
	newRequest.StartedAt = "2026-11-30T15:00:00Z"
	slices.Reverse(newRequest.EvidenceIDs)
	if r, err := db.StartExperience(newRequest); err != nil || r != (protocol.WriteResult{ID: ep.ID, Replayed: true}) {
		t.Fatalf("episode replay: %+v, %v", r, err)
	}
	changed := newRequest
	changed.Goal = "Different request"
	_, err = db.StartExperience(changed)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")

	read := func() protocol.ExperienceReadResult {
		t.Helper()
		r, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: scope, ID: ep.ID})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	got := read()
	canon, err := newRequest.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	record, err := protocol.CanonicalLearningJSON(canon.Record(ep.ID))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Experience, record) || !slices.Equal(got.EvidenceIDs, canon.EvidenceIDs) || got.Truncated || got.Attempts == nil || got.Assessments == nil || got.Applications == nil || len(got.Attempts)+len(got.Assessments)+len(got.Applications) != 0 {
		t.Fatalf("reopened episode: %+v; want %s", got.Experience, record)
	}
	requireSpikeRows(t, db, "MATCH (m:Memory {id:$id}) RETURN m.evidence_origin,m.evidence_group_id,m.observed_at,m.check_receipt;", map[string]any{"id": legacy.ID}, []any{nil, nil, nil, nil})

	citation := protocol.ExperienceReadRequest{Scope: scope, ID: ev.ID}
	proof, err := db.ReadEvidence(citation)
	if err != nil || proof.ID != ev.ID || proof.Origin != evidence.Origin || !reflect.DeepEqual(proof.CheckReceipt, evidence.CheckReceipt) {
		t.Fatalf("original evidence: %+v, %v", proof, err)
	}
	_, err = db.ReadEvidence(protocol.ExperienceReadRequest{Scope: "project:B", ID: ev.ID})
	requireCode(t, err, "NOT_FOUND")
	old, err := db.ReadEvidence(protocol.ExperienceReadRequest{Scope: scope, ID: legacy.ID})
	if err != nil || old.CheckReceipt != nil || old.Origin != "" {
		t.Fatalf("legacy evidence: %+v, %v", old, err)
	}
	// Invalidating a source preserves historical references but prevents new
	// attachments. Deletion detaches the ID without changing the original key.
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, ID: ev.ID, Key: "invalidate"}, Reason: "Corrected", Source: "Review"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(read(), got) {
		t.Fatal("invalidation rewrote history")
	}
	proof, err = db.ReadEvidence(citation)
	if err != nil || proof.Status != "invalidated" || proof.Invalidation == nil || proof.Invalidation.Reason != "Corrected" {
		t.Fatalf("invalidated evidence: %+v, %v", proof, err)
	}
	retry := newRequest
	retry.Key = "new-episode"
	_, err = db.StartExperience(retry)
	requireCode(t, err, "NOT_FOUND")
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, ID: ev.ID, Key: "drop-evidence"}); err != nil {
		t.Fatal(err)
	}
	after := read()
	_, err = db.ReadEvidence(citation)
	requireCode(t, err, "NOT_FOUND")
	if !slices.Equal(after.EvidenceIDs, []string{legacy.ID}) || bytes.Contains(after.Experience, []byte(ev.ID)) {
		t.Fatalf("deleted reference remains: %s/%v", after.Experience, after.EvidenceIDs)
	}
	if got := lookup("Olivine"); len(got) != 0 {
		t.Fatalf("deleted evidence still searchable: %+v", got)
	}
	if r, err := db.StartExperience(newRequest); err != nil || !r.Replayed || r.ID != ep.ID {
		t.Fatalf("source deletion broke exact replay: %+v, %v", r, err)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, ID: legacy.ID, Key: "drop-last-evidence"}); err != nil {
		t.Fatal(err)
	}
	if empty := read(); empty.EvidenceIDs == nil || len(empty.EvidenceIDs) != 0 {
		t.Fatalf("last source did not detach: %v", empty.EvidenceIDs)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, ID: ep.ID, Key: "drop-episode"}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	_, err = db.RecordEvidence(evidence)
	requireCode(t, err, "RESOURCE_DELETED")
	_, err = db.StartExperience(newRequest)
	requireCode(t, err, "RESOURCE_DELETED")
	_, err = db.StartExperience(changed)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	_, err = db.ReadExperience(protocol.ExperienceReadRequest{Scope: scope, ID: ep.ID})
	requireCode(t, err, "NOT_FOUND")
	requireSpikeRows(t, db, "MATCH (e:LearningExperience) RETURN e.id;", nil)
	if got := lookup("Talus"); len(got) != 0 {
		t.Fatalf("deleted episode still searchable: %+v", got)
	}
}

func TestExperienceScopeAndEmptyEpisode(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "isolation.lbug"), raceSafeMaxDBSize)
	r := experienceFixture()
	r.HostSessionID = nil
	r.Context = protocol.TaskContext{}
	r.ContextOrigins = map[string]protocol.ContextOrigin{}
	r.EvidenceIDs = []string{}
	for _, other := range []string{"project:B", "global", "absent"} {
		id := "unknown"
		if other != "absent" {
			ev, err := db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: other, Key: "evidence-" + other, Text: "Separate source", Source: "Interview", Origin: "user_statement", EvidenceGroupID: "interview", ObservedAt: r.StartedAt})
			if err != nil {
				t.Fatal(err)
			}
			id = ev.ID
		}
		bad := r
		bad.EvidenceIDs = []string{id}
		_, err := db.StartExperience(bad)
		requireCode(t, err, "NOT_FOUND")
		if err.Error() != unavailableEvidence().Error() {
			t.Fatalf("different failure for %s: %v", other, err)
		}
	}
	requireSpikeRows(t, db, "MATCH (e:LearningExperience) RETURN e.id;", nil)
	requireSpikeRows(t, db, "MATCH (s:Receipt {key:'episode-key'}) RETURN s.key;", nil)
	ep, err := db.StartExperience(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: r.Scope, ID: ep.ID})
	if err != nil || got.EvidenceIDs == nil || len(got.EvidenceIDs) != 0 || !bytes.Contains(got.Experience, []byte(`"host_session_id":null`)) {
		t.Fatalf("empty episode: %+v, %v", got, err)
	}
	_, missing := db.ReadExperience(protocol.ExperienceReadRequest{Scope: "project:B", ID: "absent"})
	_, foreign := db.ReadExperience(protocol.ExperienceReadRequest{Scope: "project:B", ID: ep.ID})
	requireCode(t, missing, "NOT_FOUND")
	requireCode(t, foreign, "NOT_FOUND")
	if missing.Error() != foreign.Error() {
		t.Fatalf("cross-project existence disclosed: %v != %v", missing, foreign)
	}
}

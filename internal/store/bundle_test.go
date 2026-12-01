package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestLearningBundleMaterialSnapshot(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "model.txt")
	if err := os.WriteFile(model, []byte("3 2\nrelocate 1 0\nloader 0 1\npackage 1 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIGBRAIN_EMBEDDINGS", model)
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	path := filepath.Join(dir, "snapshot.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	const scope = "project:A"
	const description = "Launch relocated package"
	observed := func(key, execution, text string) string {
		t.Helper()
		id, err := db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: scope, Key: key, Text: text, Source: "tools/" + execution,
			Origin: "tool_result", EvidenceGroupID: "packaging-incident", ObservedAt: "2026-11-30T12:00:00Z",
			CheckReceipt: &protocol.CheckReceipt{ExecutionID: execution, CheckDescription: description, ArtifactRef: "logs/" + execution}})
		if err != nil {
			t.Fatal(err)
		}
		return id.ID
	}
	failSource := observed("failure", "run-1", "Loader failed outside checkout")
	passSource := observed("pass", "run-2", "Copied package starts successfully")
	legacy := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "legacy", Text: "Existing installation report", Source: "Maintainer"}).ID
	withdrawn := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "unconfirmed", Text: "Superseded interpretation", Source: "Notes"}).ID
	start := experienceFixture(legacy)
	ep, err := db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	failed, err := db.RecordAttempt(protocol.AttemptRecordRequest{Scope: scope, Key: "initial", ExperienceID: ep.ID, Approach: "Copy binary", EvidenceIDs: []string{failSource}})
	if err != nil {
		t.Fatal(err)
	}
	passed, err := db.RecordAttempt(protocol.AttemptRecordRequest{Scope: scope, Key: "bundled", ExperienceID: ep.ID, Approach: "Include dependency", EvidenceIDs: []string{passSource}, PreviousAttemptID: &failed.ID})
	if err != nil {
		t.Fatal(err)
	}
	r := protocol.OutcomeAssessRequest{Scope: scope, Key: "claim", TargetKind: "attempt", TargetID: failed.ID, ExecutionID: "run-1", Result: "failure", ObservedAt: start.StartedAt, Utility: "unknown", UtilityEvidenceIDs: []string{},
		Verification: protocol.Verification{Kind: "agent_assertion", Assessor: "Agent", CheckDescription: description, EvidenceIDs: []string{withdrawn}}}
	old, err := db.AssessOutcome(r)
	if err != nil {
		t.Fatal(err)
	}
	req := protocol.LearningPrepareRequest{Scope: scope, ExperienceID: ep.ID}
	prepare := func() protocol.LearningPrepareResult {
		t.Helper()
		got, err := db.PrepareLearning(req)
		if err != nil || got.Truncated {
			t.Fatalf("prepare returned %+v, %v", got, err)
		}
		return got
	}
	beforeCorrection := prepare()
	r.Key, r.SupersedesAssessmentID = "corrected", &old.ID
	r.Verification.Kind, r.Verification.EvidenceIDs = "deterministic_check", []string{failSource}
	corrected, err := db.AssessOutcome(r)
	if err != nil {
		t.Fatal(err)
	}
	if afterCorrection := prepare(); afterCorrection.SourceSnapshot == beforeCorrection.SourceSnapshot {
		t.Fatal("replacing a relied-on assessment did not change the snapshot")
	}
	r.Key, r.TargetID, r.ExecutionID, r.Result, r.SupersedesAssessmentID = "rerun", passed.ID, "run-2", "success", nil
	r.Verification.EvidenceIDs = []string{passSource}
	success, err := db.AssessOutcome(r)
	if err != nil {
		t.Fatal(err)
	}
	baseline := prepare()
	records := map[string]map[string]any{}
	for _, raw := range baseline.Records {
		var record map[string]any
		if err := json.Unmarshal(raw, &record); err != nil {
			t.Fatal(err)
		}
		if record["scope"] != scope {
			t.Fatalf("unscoped record: %s", raw)
		}
		records[record["id"].(string)] = record
	}
	if records[old.ID] != nil || records[withdrawn] != nil || records[corrected.ID]["result"] != "failure" || records[success.ID]["result"] != "success" {
		t.Fatal("bundle omitted current results or included superseded material")
	}
	if records[failed.ID]["kind"] != "attempt" || records[passed.ID]["previous_attempt_id"] != failed.ID {
		t.Fatal("lost observed approaches")
	}
	if records[failSource]["origin"] != "tool_result" || records[failSource]["evidence_group_id"] != "packaging-incident" || records[failSource]["check_receipt"].(map[string]any)["artifact_ref"] != "logs/run-1" {
		t.Fatalf("lost original check: %+v", records[failSource])
	}
	if records[legacy]["origin"] != nil || records[legacy]["check_receipt"] != nil || records[legacy]["source"] != "Maintainer" {
		t.Fatalf("legacy origin: %+v", records[legacy])
	}
	episode := records[ep.ID]
	if episode["producer"].(map[string]any)["model"] != nil || episode["status"] != "active" {
		t.Fatalf("episode attribution: %+v", episode)
	}
	missing := episode["missing_context_fields"].([]any)
	if !slices.Contains(missing, any("target.os")) || slices.Contains(missing, any("native_library.available")) {
		t.Fatalf("missing observations: %v", missing)
	}

	// Exercise actual graph usage and populate the derived vector namespace.
	link := linkForTest(t, db, protocol.LinkRequest{Scope: scope, Key: "use-graph", FromID: failSource, ToID: passSource, Kind: "related", Weight: 1, Source: "Trial"})
	_, err = db.Feedback(protocol.FeedbackRequest{FeedbackTarget: protocol.FeedbackTarget{Scope: scope, Key: "used", RelationshipID: link.ID, Author: "Maintainer", Source: "Trial"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := queryForTest(t, db, protocol.QueryRequest{Scope: scope, Mode: "hybrid", Text: "loader"}); got.Fallback != "" {
		t.Fatalf("failed to exercise actual vector index: %+v", got)
	}
	if _, err := os.Stat(path + ".vectors"); err != nil {
		t.Fatal(err)
	}
	recordForTest(t, db, protocol.RecordRequest{Scope: "project:B", Key: "private", Text: "Foreign private loader failure", Source: "Private build"})
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, Key: "irrelevant", ID: withdrawn}, Reason: "Old interpretation", Source: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(prepare(), baseline) {
		t.Fatal("incidental state changed bundle bytes or fingerprint")
	}

	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	if !reflect.DeepEqual(prepare(), baseline) {
		t.Fatal("material bundle changed on restart")
	}
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, Key: "retract", ID: failSource}, Reason: "Wrong artifact", Source: "Runner review"}); err != nil {
		t.Fatal(err)
	}
	invalid := prepare()
	if baseline.SourceSnapshot == invalid.SourceSnapshot || !bytes.Contains(joinedBundleRecords(invalid), []byte(`"status":"invalidated"`)) {
		t.Fatal("source invalidation did not change material")
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, Key: "erase", ID: failSource}); err != nil {
		t.Fatal(err)
	}
	deleted := prepare()
	if deleted.SourceSnapshot == invalid.SourceSnapshot || bytes.Contains(joinedBundleRecords(deleted), []byte(failSource)) {
		t.Fatal("deleted evidence survived in bundle")
	}
	_, err = db.PrepareLearning(protocol.LearningPrepareRequest{Scope: "project:B", ExperienceID: ep.ID})
	requireCode(t, err, "NOT_FOUND")
}

func TestLearningBundleBoundsAndSourceMembership(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "bounded.lbug"), raceSafeMaxDBSize)
	const scope = "project:A"
	var ids []string
	for _, key := range []string{"a", "b", "c"} {
		id := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: key, Text: strings.Repeat("&", protocol.MaxMemoryTextBytes), Source: "Large v8 report"})
		ids = append(ids, id.ID)
	}
	ep, err := db.StartExperience(experienceFixture(ids...))
	if err != nil {
		t.Fatal(err)
	}
	out, err := db.PrepareLearning(protocol.LearningPrepareRequest{Scope: scope, ExperienceID: ep.ID})
	if err != nil || !out.Truncated {
		t.Fatalf("oversized v8 corpus: truncated=%t, err=%v", out.Truncated, err)
	}
	var frame bytes.Buffer
	if err := protocol.Encode(&frame, out, nil); err != nil || frame.Len() > protocol.MaxLearningResponseBytes {
		t.Fatalf("invalid bounded envelope, len %d: %v", frame.Len(), err)
	}
	proposal := consolidateForTest(t, db, protocol.ConsolidateRequest{Scope: scope, Key: "derived", EvidenceIDs: ids[:1]})
	foreign := recordForTest(t, db, protocol.RecordRequest{Scope: "project:B", Key: "sensitive", Text: "Private", Source: "Private build"})
	rows, partial, err := db.bundleEvidence(scope, []string{ids[0], ids[0], proposal.ID, foreign.ID, "unavailable"})
	if err != nil || !partial || len(rows) != 1 || !bytes.Contains(rows[0], []byte(ids[0])) || bytes.Contains(rows[0], []byte(foreign.ID)) {
		t.Fatalf("source membership: rows=%d, partial=%t, err=%v", len(rows), partial, err)
	}
}

func joinedBundleRecords(b protocol.LearningPrepareResult) []byte {
	var all bytes.Buffer
	for _, raw := range b.Records {
		all.Write(raw)
	}
	return all.Bytes()
}

func TestLearningBundleFlagsSourceInspectionLimit(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "many.lbug"), raceSafeMaxDBSize)
	const scope = "project:A"
	ids := make([]string, maxBundleSources+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("e-%04d", i)
	}
	spikeQuery(t, db, `UNWIND CAST($ids AS STRING[]) AS sourceID CREATE (:Memory {id:sourceID,scope:$scope,
memory_type:'observation',status:'active',text:'Report',source:'Check',recorded_at:'2026-11-30T00:00:00Z'});`, map[string]any{"scope": scope, "ids": ids})
	ep, err := db.StartExperience(experienceFixture())
	if err != nil {
		t.Fatal(err)
	}
	for chunk := range slices.Chunk(ids, 100) {
		if _, err := db.RecordAttempt(protocol.AttemptRecordRequest{Scope: scope, Key: chunk[0], ExperienceID: ep.ID, Approach: "Inspect the check", EvidenceIDs: chunk}); err != nil {
			t.Fatal(err)
		}
	}
	out, err := db.PrepareLearning(protocol.LearningPrepareRequest{Scope: scope, ExperienceID: ep.ID})
	if err != nil || !out.Truncated {
		t.Fatalf("expected a partial bundle, got truncated=%t, %v", out.Truncated, err)
	}
	var sources []string
	for _, raw := range out.Records {
		var record struct{ Kind, ID string }
		if err := json.Unmarshal(raw, &record); err != nil {
			t.Fatal(err)
		}
		if record.Kind == "evidence" {
			sources = append(sources, record.ID)
		}
	}
	if !slices.Equal(sources, ids[:maxBundleSources]) {
		t.Fatalf("source limit returned %d records", len(sources))
	}
}

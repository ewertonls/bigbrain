package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func historyAssessment(scope, kind, id, key string) protocol.OutcomeAssessRequest {
	return protocol.OutcomeAssessRequest{
		Scope: scope, TargetKind: kind, TargetID: id, Key: key, ExecutionID: "run",
		Result: "success", ObservedAt: "2026-11-01T00:00:00Z", Utility: "unknown", UtilityEvidenceIDs: []string{},
		Verification: protocol.Verification{Kind: "agent_assertion", Assessor: "host", CheckDescription: "Launch moved executable", EvidenceIDs: []string{}},
	}
}

func TestEpisodeHistoryRetractsVerificationAndCascades(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	start := experienceFixture()
	episode, err := db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	source := protocol.EvidenceRecordRequest{
		Scope: start.Scope, Key: "evidence", Text: "Loader check passed", Source: "loader.log", Origin: "tool_result",
		ObservedAt: start.StartedAt, EvidenceGroupID: "incident",
		CheckReceipt: &protocol.CheckReceipt{ExecutionID: "run", CheckDescription: "Launch moved executable", ArtifactRef: "file:loader.log"},
	}
	ev, err := db.RecordEvidence(source)
	if err != nil {
		t.Fatal(err)
	}
	try := protocol.AttemptRecordRequest{Scope: start.Scope, Key: "try", ExperienceID: episode.ID, Approach: "Relocate package", EvidenceIDs: []string{ev.ID}}
	attempt, err := db.RecordAttempt(try)
	if err != nil {
		t.Fatal(err)
	}
	req := historyAssessment(start.Scope, "attempt", attempt.ID, "first")
	first, err := db.AssessOutcome(req)
	if err != nil {
		t.Fatal(err)
	}
	fix := req
	fix.Key = "fix"
	fix.SupersedesAssessmentID = &first.ID
	fix.Verification.Kind = "deterministic_check"
	fix.Verification.EvidenceIDs = []string{ev.ID}
	corrected, err := db.AssessOutcome(fix)
	if err != nil {
		t.Fatal(err)
	}
	summary := historyAssessment(start.Scope, "experience", episode.ID, "task")
	summary.Result = "partial"
	if _, err := db.AssessOutcome(summary); err != nil {
		t.Fatal(err)
	}

	read := func() protocol.ExperienceReadResult {
		t.Helper()
		page, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: start.Scope, ID: episode.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Assessments) != 3 || len(page.Attempts) != 1 || page.Truncated {
			t.Fatalf("incorrect history counts: %d/%d, truncated=%v", len(page.Assessments), len(page.Attempts), page.Truncated)
		}
		return page
	}
	checkProof := func(want bool) protocol.ExperienceReadResult {
		t.Helper()
		page := read()
		var head, old protocol.OutcomeReadRecord
		for _, raw := range page.Assessments {
			var item protocol.OutcomeReadRecord
			if err := json.Unmarshal(raw, &item); err != nil {
				t.Fatal(err)
			}
			switch item.ID {
			case first.ID:
				old = item
			case corrected.ID:
				head = item
			}
		}
		if old.ID != first.ID || old.Effective || old.IndependentlyVerified || !head.Effective || head.IndependentlyVerified != want {
			t.Fatalf("old=%+v, head=%+v", old, head)
		}
		return page
	}
	if page := checkProof(true); !slices.Equal(page.EvidenceIDs, []string{ev.ID}) {
		t.Fatalf("incomplete evidence union: %v", page.EvidenceIDs)
	}
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{ID: ev.ID, Scope: start.Scope, Key: "invalidate"}, Reason: "Mismeasured", Source: "operator"}); err != nil {
		t.Fatal(err)
	}
	checkProof(false)
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: start.Scope, ID: ev.ID, Key: "delete-check"}); err != nil {
		t.Fatal(err)
	}
	page := checkProof(false)
	wire, err := json.Marshal(page)
	if err != nil || bytes.Contains(wire, []byte(ev.ID)) {
		t.Fatalf("deleted verification ID in history: %s, err %v", wire, err)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: start.Scope, ID: episode.ID, Key: "delete-task"}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	for _, table := range []string{"LearningAttempt", "LearningOutcome", "LearningExperience"} {
		requireSpikeRows(t, db, "MATCH (n:"+table+") RETURN count(n);", nil, []any{int64(0)})
	}
	_, err = db.RecordAttempt(try)
	requireCode(t, err, "RESOURCE_DELETED")
	for _, r := range []protocol.OutcomeAssessRequest{req, fix, summary} {
		_, err := db.AssessOutcome(r)
		requireCode(t, err, "RESOURCE_DELETED")
	}
}

func TestEpisodeHistoryTruncatesWholeRowsAfterCheckingSuccessors(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "budget.lbug"), raceSafeMaxDBSize)
	start := experienceFixture()
	ep, err := db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	r := historyAssessment(start.Scope, "experience", ep.ID, "first")
	first, err := db.AssessOutcome(r)
	if err != nil {
		t.Fatal(err)
	}
	large := r
	large.Verification.CheckDescription = strings.Repeat("<", 7900)
	for i := range 24 {
		large.Key = fmt.Sprintf("run-%02d", i)
		large.ExecutionID = large.Key
		if _, err := db.AssessOutcome(large); err != nil {
			t.Fatal(err)
		}
	}
	r.Key = "correction"
	r.SupersedesAssessmentID = &first.ID
	if _, err := db.AssessOutcome(r); err != nil {
		t.Fatal(err)
	}
	page, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: start.Scope, ID: ep.ID})
	if err != nil {
		t.Fatal(err)
	}
	var wire bytes.Buffer
	if err := protocol.Encode(&wire, page, nil); err != nil {
		t.Fatal(err)
	}
	if !page.Truncated || len(page.Assessments) < 17 || len(page.Assessments) >= 26 || wire.Len() > protocol.MaxLearningResponseBytes || wire.Len() < protocol.MaxLearningResponseBytes-50000 {
		t.Fatalf("truncation: %d bytes, %d assessments, truncated=%t", wire.Len(), len(page.Assessments), page.Truncated)
	}
	var original protocol.OutcomeReadRecord
	if err := json.Unmarshal(page.Assessments[0], &original); err != nil {
		t.Fatal(err)
	}
	if original.ID != first.ID || original.Effective {
		t.Fatalf("omitted correction left wrong head: %+v", original)
	}
}

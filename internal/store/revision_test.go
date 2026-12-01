package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestRestoreIncludesObservationsFromTheHistoricalBase(t *testing.T) {
	q := newQualificationFixture(t, nil)
	family, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	edit := func(head int64, support, contrary []string, observed ...string) string {
		t.Helper()
		key := strconv.FormatInt(head, 10)
		episode := experienceFixture(observed...)
		episode.Key, episode.TaskID = "episode-"+key, "task-"+key
		start, err := q.db.StartExperience(episode)
		if err != nil {
			t.Fatal(err)
		}
		base := &protocol.KnowledgeBase{KnowledgeID: family.ID, ExpectedRevision: head}
		bundle, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: episode.Scope, ExperienceID: start.ID, Base: base})
		if err != nil || bundle.Truncated {
			t.Fatalf("prepare change %s: %v, %v", key, bundle.Truncated, err)
		}
		candidate := q.proposal
		candidate.Base, candidate.ExperienceID, candidate.SourceSnapshot = base, start.ID, bundle.SourceSnapshot
		candidate.Key, candidate.Statement = "draft-"+key, "Reviewed change "+key
		candidate.SupportingEvidenceIDs, candidate.ContraryEvidenceIDs = support, contrary
		p, err := q.db.SubmitLearning(candidate)
		if err != nil {
			t.Fatal(err)
		}
		_, err = q.db.ReviseKnowledge(protocol.KnowledgeReviseRequest{Scope: episode.Scope, Key: "accept-" + key,
			KnowledgeID: family.ID, ExpectedRevision: head, SourceSnapshot: candidate.SourceSnapshot, Review: q.review.ReviewAttribution, ProposalID: &p.ID})
		if err != nil {
			t.Fatal(err)
		}
		return start.ID
	}
	// Revision 2 cites only material reached via revision 1. Its own episode
	// contains no direct observations. Revision 3 uses a different source.
	episode := edit(1, []string{q.source}, []string{q.report})
	separate := candidateEvidenceForTest(t, q.db, "Separate package check", "tool_result")
	edit(2, []string{separate}, []string{}, separate)
	prepare := protocol.KnowledgeRestorePrepareRequest{Scope: q.review.Scope, KnowledgeID: family.ID, ExpectedRevision: 3, RevertRevision: 2}
	bundle, err := q.db.PrepareRestore(prepare)
	if err != nil || bundle.Truncated || bundle.ExperienceID != episode {
		t.Fatalf("historical bundle: episode %s, truncated=%v, err=%v", bundle.ExperienceID, bundle.Truncated, err)
	}
	found := map[string]bool{}
	for _, raw := range bundle.Records {
		var record struct{ Kind, ID string }
		if err := json.Unmarshal(raw, &record); err != nil {
			t.Fatal(err)
		}
		if record.Kind == "evidence" {
			found[record.ID] = true
		}
	}
	if !found[q.source] || !found[q.report] || !found[separate] {
		t.Fatalf("historical support, counterevidence and current head sources: %v", found)
	}
	change := protocol.KnowledgeReviseRequest{Scope: prepare.Scope, Key: "restore-2", KnowledgeID: prepare.KnowledgeID,
		ExpectedRevision: 3, SourceSnapshot: bundle.SourceSnapshot, Review: q.review.ReviewAttribution, RevertRevision: &prepare.RevertRevision}
	if _, err := q.db.ReviseKnowledge(change); err != nil {
		t.Fatal(err)
	}
	head, err := q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: prepare.Scope, KnowledgeID: family.ID})
	if err != nil || head.Revision.Revision != 4 || head.Revision.Statement != "Reviewed change 1" || head.SupportStatus != "current" {
		t.Fatalf("restored historical observations: %+v, %v", head, err)
	}
}

// Keep the full original proposal, including contrary evidence, so the
// restore can be checked after changes to the evidence or the review policy.
func pendingRevision(t *testing.T) (qualificationFixture, protocol.KnowledgeReviseRequest) {
	t.Helper()
	q := newQualificationFixture(t, nil)
	family, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	base := protocol.KnowledgeBase{KnowledgeID: family.ID, ExpectedRevision: 1}
	bundle, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: q.review.Scope, ExperienceID: q.episode, Base: &base})
	if err != nil || bundle.Truncated {
		t.Fatalf("prepare edit: truncated=%v, err=%v", bundle.Truncated, err)
	}
	edit := q.proposal
	edit.Key, edit.Base, edit.SourceSnapshot = "narrow-warning", &base, bundle.SourceSnapshot
	edit.ExcludedWhen = []protocol.Condition{{Field: "target.os", Op: "eq", Value: "linux"}}
	edit.Statement = "Check loader paths on the remaining dynamic targets."
	candidate, err := q.db.SubmitLearning(edit)
	if err != nil {
		t.Fatal(err)
	}
	return q, protocol.KnowledgeReviseRequest{
		Scope: edit.Scope, Key: "review-narrowing", KnowledgeID: family.ID, ExpectedRevision: 1,
		ProposalID: &candidate.ID, SourceSnapshot: bundle.SourceSnapshot, Review: q.review.ReviewAttribution,
	}
}

func restoreRequest(t *testing.T, q qualificationFixture, family string, head, old int64, key string) protocol.KnowledgeReviseRequest {
	t.Helper()
	bundle, err := q.db.PrepareRestore(protocol.KnowledgeRestorePrepareRequest{Scope: q.review.Scope,
		KnowledgeID: family, ExpectedRevision: head, RevertRevision: old})
	if err != nil || bundle.Truncated {
		t.Fatalf("prepare restore: truncated=%v, err=%v", bundle.Truncated, err)
	}
	return protocol.KnowledgeReviseRequest{Scope: q.review.Scope, Key: key, KnowledgeID: family, ExpectedRevision: head,
		SourceSnapshot: bundle.SourceSnapshot, Review: q.review.ReviewAttribution, RevertRevision: &old}
}

func TestRevisionAbortAndRestorePolicy(t *testing.T) {
	q, change := pendingRevision(t)
	q.db.BeforeCommit = func() { panic("interrupt revision") }
	func() {
		defer func() {
			if got := recover(); got != "interrupt revision" {
				t.Fatalf("failed to reach precommit: %v", got)
			}
		}()
		_, _ = q.db.ReviseKnowledge(change)
	}()
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	assertQualificationCounts(t, q.db, 1, 1)
	requireSpikeRows(t, q.db, "MATCH (r:Receipt {operation:'knowledge-revise-v1'}) RETURN count(*);", nil, []any{int64(0)})
	h := historyForTest(t, q.db, change.Scope, *change.ProposalID)
	if h.Candidate.Lifecycle != "candidate" || len(h.Candidate.Reviews) != 0 {
		t.Fatalf("aborted change was recorded: %+v", h.Candidate)
	}
	update, err := q.db.ReviseKnowledge(change)
	if err != nil || update.Replayed {
		t.Fatalf("first committed change: %+v, %v", update, err)
	}
	restore := restoreRequest(t, q, change.KnowledgeID, 2, 1, "restore-original")
	policy := filepath.Join(filepath.Dir(q.path), "review-policy.json")
	if err := os.WriteFile(policy, []byte(`{"policy_version":"assisted-v1","grants":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = q.db.ReviseKnowledge(restore)
	requireCode(t, err, "REVIEW_REQUIRED")
	if got, err := q.db.ReviseKnowledge(change); err != nil || !got.Replayed || got.ID != update.ID {
		t.Fatalf("prior grant replay: %+v, %v", got, err)
	}
	if err := os.WriteFile(policy, []byte(qualificationPolicy), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = q.db.RecordAttempt(protocol.AttemptRecordRequest{Scope: change.Scope, Key: "new-trial", ExperienceID: q.episode,
		Approach: "Repeat from a clean build directory", EvidenceIDs: []string{q.source}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.db.ReviseKnowledge(restore)
	requireCode(t, err, "STALE_SNAPSHOT")
	restore = restoreRequest(t, q, change.KnowledgeID, 2, 1, restore.Key)
	if _, err := q.db.ReviseKnowledge(restore); err != nil {
		t.Fatal(err)
	}
	// A second-generation restore must preserve the original observations
	// and identify the ordinal the reviewer actually selected.
	for _, step := range []struct {
		head, old int64
		key       string
	}{{3, 2, "restore-edit"}, {4, 3, "restore-previous-restore"}} {
		request := restoreRequest(t, q, change.KnowledgeID, step.head, step.old, step.key)
		if _, err := q.db.ReviseKnowledge(request); err != nil {
			t.Fatal(err)
		}
	}
	head, err := q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: change.Scope, KnowledgeID: change.KnowledgeID})
	if err != nil || head.Revision.Revision != 5 || head.Revision.RevertRevision == nil || *head.Revision.RevertRevision != 3 ||
		head.Revision.Statement != q.proposal.Statement || head.SupportStatus != "current" {
		t.Fatalf("restored content and lineage: %+v, %v", head, err)
	}
	fromFirst := restoreRequest(t, q, change.KnowledgeID, 5, 1, "original-content")
	fromThird := restoreRequest(t, q, change.KnowledgeID, 5, 3, "same-content")
	if fromFirst.SourceSnapshot == fromThird.SourceSnapshot {
		t.Fatal("different historical choices produced the same restore snapshot")
	}
	fromFirst.SourceSnapshot = fromThird.SourceSnapshot
	_, err = q.db.ReviseKnowledge(fromFirst)
	requireCode(t, err, "STALE_SNAPSHOT")
}

func TestRestoreRechecksHistoricalSources(t *testing.T) {
	for _, tc := range []struct {
		label  string
		mutate func(*testing.T, qualificationFixture)
	}{
		{"invalidated contrary evidence", func(t *testing.T, q qualificationFixture) {
			_, err := q.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{
				Scope: q.review.Scope, Key: "invalid-contrary", ID: q.contrary}, Source: "Corrected trace", Reason: "Wrong executable"})
			if err != nil {
				t.Fatal(err)
			}
		}},
		{"erased support", func(t *testing.T, q qualificationFixture) {
			if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: q.review.Scope, Key: "erase", ID: q.source}); err != nil {
				t.Fatal(err)
			}
		}},
		{"erased source proposal", func(t *testing.T, q qualificationFixture) {
			if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: q.review.Scope, Key: "erase", ID: q.review.ProposalID}); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			q, edit := pendingRevision(t)
			if _, err := q.db.ReviseKnowledge(edit); err != nil {
				t.Fatal(err)
			}
			restore := restoreRequest(t, q, edit.KnowledgeID, 2, 1, "restore")
			tc.mutate(t, q)
			// When preparation can still inspect the historical material, even
			// the updated digest cannot authorize restoration of lost proof.
			refreshed, err := q.db.PrepareRestore(protocol.KnowledgeRestorePrepareRequest{Scope: edit.Scope,
				KnowledgeID: edit.KnowledgeID, ExpectedRevision: 2, RevertRevision: 1})
			if err == nil {
				restore.SourceSnapshot = refreshed.SourceSnapshot
			} else {
				requireCode(t, err, "STALE_SNAPSHOT")
			}
			_, err = q.db.ReviseKnowledge(restore)
			requireCode(t, err, "STALE_SNAPSHOT")
			head, err := q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: edit.Scope, KnowledgeID: edit.KnowledgeID})
			if err != nil || head.Revision.Revision != 2 {
				t.Fatalf("failed restore changed the head: %+v, %v", head, err)
			}
			requireSpikeRows(t, q.db, "MATCH (r:Receipt {key:'restore'}) RETURN count(*);", nil, []any{int64(0)})
		})
	}
}

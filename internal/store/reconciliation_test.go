package store

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestReconcilePublishedLessonWithPrivateCounterexample(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.lbug")
	db := openTestStore(t, path)
	record := func(scope, text, source string) string {
		return recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: text, Text: text, Source: source}).ID
	}
	observation := record("project:A", "Receiver failed at peak load.", "A's private trial")
	proposal := consolidateForTest(t, db, protocol.ConsolidateRequest{Scope: "project:A", Key: "draft", EvidenceIDs: []string{observation}})
	approved := protocol.PublishRequest{Scope: "project:A", Key: "publish", ProposalID: proposal.ID, Approve: true,
		Text: "Batch receiver requests.", Source: "Approved quota guidance"}
	lesson, err := db.Publish(approved)
	if err != nil {
		t.Fatal(err)
	}
	const scope = "project:B"
	counter := record(scope, "Batching increased latency on dedicated receivers.", "B trial 7")
	request := protocol.ReconcileRequest{Scope: scope, Key: "review", SupportingID: lesson.ID, ContraryID: counter,
		Outcome: "supersedes", SupersedingSide: "contrary", Text: "Use immediate delivery for dedicated receivers.",
		AppliesWhen: "Dedicated receivers have no shared quota.", Rationale: "B's trial measured excess batch latency.",
		Author: "B reviewer", Source: "Review 12"}
	_, err = db.Reconcile(request)
	requireCode(t, err, "NOT_FOUND")
	request.IncludeGlobal = true
	invisible := request
	invisible.SupportingID = observation
	_, err = db.Reconcile(invisible)
	requireCode(t, err, "NOT_FOUND")
	review, err := db.Reconcile(request)
	if err != nil || review.ID == "" || review.Replayed {
		t.Fatalf("create review: %+v, %v", review, err)
	}
	history := func(id, scope string, global bool) protocol.HistoryResult {
		t.Helper()
		h, err := db.History(protocol.HistoryRequest{Scope: scope, IncludeGlobal: global, ID: id})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	full := history(review.ID, scope, true)
	want := protocol.Reconciliation{Outcome: request.Outcome, SupersedingSide: request.SupersedingSide,
		AppliesWhen: request.AppliesWhen, Rationale: request.Rationale, Author: request.Author}
	if full.Memory.Type != "reconciliation" || full.Memory.Text != request.Text || full.Memory.Source != request.Source ||
		full.Memory.Scope != scope || full.Reconciliation == nil || *full.Reconciliation != want || len(full.Related) != 2 {
		t.Fatalf("reconciliation: %+v, metadata %+v", full, full.Reconciliation)
	}
	claims := map[string]string{"supporting_claim": lesson.ID, "contrary_claim": counter}
	for _, related := range full.Related {
		p := related.Path
		wantSource := approved.Source
		if p.Kind == "contrary_claim" {
			wantSource = "B trial 7"
		}
		if related.ID != claims[p.Kind] || related.Source != wantSource || p.Scope != scope ||
			p.FromID != review.ID || p.ToID != related.ID || p.Direction != "forward" || p.Source != request.Source {
			t.Fatalf("lost claim or review provenance: %+v", related)
		}
		delete(claims, p.Kind)
	}
	local := history(review.ID, scope, false)
	if len(local.Related) != 1 || local.Related[0].ID != counter {
		t.Fatalf("global claim visible without opt-in: %+v", local)
	}
	for _, reader := range []string{"global", "project:A"} {
		_, err := db.History(protocol.HistoryRequest{Scope: reader, IncludeGlobal: reader != "global", ID: review.ID})
		requireCode(t, err, "NOT_FOUND")
		for _, related := range history(lesson.ID, reader, reader != "global").Related {
			if related.ID == review.ID || related.Path.Scope == scope {
				t.Fatalf("B's review visible from the global lesson in %s: %+v", reader, related)
			}
		}
	}
	// An ordinary relationship cannot relabel a third memory as a reviewed claim.
	_, err = db.Link(protocol.LinkRequest{Scope: scope, Key: "extra", FromID: review.ID, ToID: counter,
		Kind: "supporting_claim", Source: "Later report", Weight: 1})
	requireCode(t, err, "NOT_FOUND")
	db.Close()
	db = openTestStore(t, path)
	if got := history(review.ID, scope, true); !reflect.DeepEqual(got, full) {
		t.Fatalf("review history changed after reopen: %+v", got)
	}
	flipped := request
	flipped.SupersedingSide = "supporting"
	_, err = db.Reconcile(flipped)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	_, err = db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, Key: "withdraw", ID: counter},
		Reason: "Repeating the trial", Source: "Review 13"})
	if err != nil {
		t.Fatal(err)
	}
	fresh := request
	fresh.Key = "new review"
	_, err = db.Reconcile(fresh)
	requireCode(t, err, "NOT_FOUND")
	if got, err := db.Reconcile(request); err != nil || !got.Replayed || got.ID != review.ID {
		t.Fatalf("review replay after trial invalidation: %+v, %v", got, err)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: scope, Key: "delete", ID: review.ID}); err != nil {
		t.Fatal(err)
	}
	_, err = db.Reconcile(request)
	requireCode(t, err, "RESOURCE_DELETED")
}

func TestRevisionReviewHistoryDeletionAndWarmIndex(t *testing.T) {
	q := newQualificationFixture(t, nil)
	local := acceptConflictFixture(t, q, q.review)
	putAdviceFixture(t, q.db, "global", "public", "Try the installed application", q.proposal.AppliesWhen, "")
	req := protocol.KnowledgeReconcileRequest{Scope: q.review.Scope, Key: "local-comparison", IncludeGlobal: true,
		Supporting: protocol.ReconciliationRevision{KnowledgeID: local.KnowledgeID, Revision: 1},
		Contrary:   protocol.ReconciliationRevision{KnowledgeID: "public", Revision: 1},
		Outcome:    "disputed", Text: "Chrysoprase check", Source: "Two installations", Rationale: "Observed incompatible outcomes", Author: "Maintainer"}
	query := protocol.QueryRequest{Scope: req.Scope, Mode: "text", Text: "chrysoprase"}
	count := func(want int) {
		t.Helper()
		if got := len(queryForTest(t, q.db, query).Matches); got != want {
			t.Fatalf("indexed review count = %d, want %d", got, want)
		}
	}
	count(0)
	review, err := q.db.ReconcileKnowledge(req)
	if err != nil {
		t.Fatal(err)
	}
	count(1)
	history := func(includeGlobal, wantPair bool) {
		t.Helper()
		result, err := q.db.History(protocol.HistoryRequest{Scope: req.Scope, ID: review.ID, IncludeGlobal: includeGlobal})
		if err != nil || result.Reconciliation == nil {
			t.Fatalf("review history: %+v, %v", result, err)
		}
		r := result.Reconciliation
		if wantPair {
			if r.Supporting == nil || r.Contrary == nil || *r.Supporting != req.Supporting || *r.Contrary != req.Contrary {
				t.Fatalf("incorrect endpoint revisions: %+v", r)
			}
		} else if r.Supporting != nil || r.Contrary != nil {
			t.Fatalf("partially visible pair: %+v", r)
		}
	}
	history(true, true)
	history(false, false)
	_, err = q.db.History(protocol.HistoryRequest{Scope: "project:B", ID: review.ID, IncludeGlobal: true})
	requireCode(t, err, "NOT_FOUND")
	if _, err := q.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: "global", ID: "public", Key: "withdraw-public"}); err != nil {
		t.Fatal(err)
	}
	history(true, false)
	if got, err := q.db.ReconcileKnowledge(req); err != nil || !got.Replayed || got.ID != review.ID {
		t.Fatalf("retained review receipt: %+v, %v", got, err)
	}
	if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: req.Scope, ID: review.ID, Key: "erase-comparison"}); err != nil {
		t.Fatal(err)
	}
	count(0)
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	_, err = q.db.ReconcileKnowledge(req)
	requireCode(t, err, "RESOURCE_DELETED")
	req.Text = "Changed review"
	_, err = q.db.ReconcileKnowledge(req)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	requireSpikeRows(t, q.db, "MATCH ()-[e:LearningClaim]->() RETURN count(*);", nil, []any{int64(0)})
}

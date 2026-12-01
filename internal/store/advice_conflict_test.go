package store

import (
	"fmt"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func acceptConflictFixture(t *testing.T, q qualificationFixture, request protocol.KnowledgeQualifyRequest) protocol.KnowledgeRevision {
	t.Helper()
	accepted, err := q.db.QualifyKnowledge(request)
	if err != nil {
		t.Fatal(err)
	}
	knowledge, err := q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: request.Scope, KnowledgeID: accepted.ID})
	if err != nil {
		t.Fatal(err)
	}
	return knowledge.Revision
}

func reconcileConflictFixture(t *testing.T, db *Store, scope, tag, left, right, outcome, side string, includeGlobal bool) string {
	t.Helper()
	write, err := db.Reconcile(protocol.ReconcileRequest{Scope: scope, Key: tag, SupportingID: left, ContraryID: right, Outcome: outcome, SupersedingSide: side, Text: "Recorded conflict", AppliesWhen: "Same release task", Rationale: "Independent reports differ", Author: "Maintainer", Source: "Local review", IncludeGlobal: includeGlobal})
	if err != nil {
		t.Fatal(err)
	}
	return write.ID
}

func requireAdviceConflicts(t *testing.T, db *Store, rev protocol.KnowledgeRevision, includeGlobal bool, budget int, exhausted bool, ids ...string) {
	t.Helper()
	pairs, more, err := db.reviewConflicts(rev, protocol.TaskAdviceRequest{Scope: rev.Scope, Context: protocol.TaskContext{"language": "go"}, IncludeGlobal: includeGlobal}, budget, forTaskAdvice)
	var got []string
	for _, p := range pairs {
		got = append(got, p.ReviewID)
	}
	got = slices.Compact(got)
	slices.Sort(ids)
	if err != nil || more != exhausted || !slices.Equal(got, ids) {
		t.Fatalf("family %s with budget %d returned conflicts %v, exhausted=%v, err=%v; want %v, exhausted=%v", rev.KnowledgeID, budget, got, more, err, ids, exhausted)
	}
}

func TestAdviceConflictExpandsAcrossQualifiedFamilies(t *testing.T) {
	q := newQualificationFixture(t, nil)
	first := acceptConflictFixture(t, q, q.review)
	source := candidateEvidenceForTest(t, q.db, "Other machine", "tool_result")
	start := experienceFixture(source)
	start.Key = "second-task"
	ep, err := q.db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	other := candidateForTest(t, q.db, ep.ID, source)
	other.Key, other.Statement = "other-proposal", "Perform a different check"
	proposal, err := q.db.SubmitLearning(other)
	if err != nil {
		t.Fatal(err)
	}
	review := q.review
	review.Key, review.ProposalID, review.SourceSnapshot = "qualify-other", proposal.ID, other.SourceSnapshot
	second := acceptConflictFixture(t, q, review)
	assert := func(rev protocol.KnowledgeRevision, ids ...string) {
		t.Helper()
		requireAdviceConflicts(t, q.db, rev, false, 8, false, ids...)
	}
	assert(first)
	assert(second)
	dispute := reconcileConflictFixture(t, q.db, first.Scope, "disputed", q.review.ProposalID, proposal.ID, "disputed", "", false)
	assert(first, dispute)
	assert(second, dispute)
	// Advice inspects either family by itself. Changing the counterpart's
	// rank or the retrieval page never hides the other side of this review.
	if _, err := q.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: first.Scope, Key: "withdraw-review", ID: dispute}, Reason: "Replaced by new review", Source: "Maintainer"}); err != nil {
		t.Fatal(err)
	}
	assert(first)
	assert(second)
	supersession := reconcileConflictFixture(t, q.db, first.Scope, "supersedes", q.source, source, "supersedes", "contrary", false)
	assert(first, supersession)
	assert(second)
	split := reconcileConflictFixture(t, q.db, first.Scope, "split", q.source, source, "different_contexts", "", false)
	assert(first, supersession, split)
	assert(second, split)
	if _, err := q.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: first.Scope, Key: "withdraw-other-source", ID: source}, Reason: "Unreliable report", Source: "Maintainer"}); err != nil {
		t.Fatal(err)
	}
	assert(first)
	// The original contrary observation belongs to this claim even if it was
	// never counted among the required supporting sources.
	independent := recordForTest(t, q.db, protocol.RecordRequest{Scope: first.Scope, Key: "independent", Text: "Another observation", Source: "Trial"}).ID
	negative := reconcileConflictFixture(t, q.db, first.Scope, "contrary-observation", q.contrary, independent, "disputed", "", false)
	assert(first, negative)
	// Removing the draft redacts its links; the independently retained
	// revision still sees disputes against its own surviving support.
	surviving := reconcileConflictFixture(t, q.db, first.Scope, "original-support", q.report, independent, "disputed", "", false)
	if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: first.Scope, Key: "erase-draft", ID: q.review.ProposalID}); err != nil {
		t.Fatal(err)
	}
	ids, more, err := q.db.reviewConflicts(first, protocol.TaskAdviceRequest{Scope: first.Scope}, 8, forTaskAdvice)
	if err != nil || more || !slices.ContainsFunc(ids, func(p protocol.AdviceConflict) bool { return p.ReviewID == surviving }) {
		t.Fatalf("retained support dispute: %v, %v", ids, err)
	}
}

func TestAdviceConflictBudgetOnlyIncludesVisibleRelevantPairs(t *testing.T) {
	q := newQualificationFixture(t, nil)
	rev := acceptConflictFixture(t, q, q.review)
	const scope = "project:A"
	public := recordForTest(t, q.db, protocol.RecordRequest{Scope: "global", Key: "public", Text: "Approved public guidance", Source: "Published manual"}).ID
	foreign := recordForTest(t, q.db, protocol.RecordRequest{Scope: "project:B", Key: "private", Text: "Private check", Source: "B label"}).ID
	reconcileConflictFixture(t, q.db, "project:B", "foreign review", foreign, public, "disputed", "", true)
	cross := reconcileConflictFixture(t, q.db, scope, "local public review", q.report, public, "disputed", "", true)
	requireAdviceConflicts(t, q.db, rev, false, 0, false)
	requireAdviceConflicts(t, q.db, rev, true, 1, false, cross)
	// Public advice consults only public reconciliation state.
	spikeQuery(t, q.db, `CREATE (:LearningRevision {scope:'global',id:$id,knowledge_id:$id,revision:1,lifecycle:'qualified',payload:'{}'});`, map[string]any{"id": public})
	requireAdviceConflicts(t, q.db, protocol.KnowledgeRevision{Scope: "global", KnowledgeID: public, Revision: 1}, true, 0, false)
	for i := range 3 {
		label := fmt.Sprintf("resolved-%d", i)
		endpoint := recordForTest(t, q.db, protocol.RecordRequest{Scope: scope, Key: label, Text: "Another claim", Source: "Trial"}).ID
		reconcileConflictFixture(t, q.db, scope, "review-"+label, q.review.ProposalID, endpoint, "supersedes", "supporting", false)
	}
	// The first two reviews appear to clear this candidate. A third review
	// remains uninspected, so the selector must still withhold the result.
	requireAdviceConflicts(t, q.db, rev, false, 2, true)
	requireAdviceConflicts(t, q.db, rev, false, 3, false)
	requireAdviceConflicts(t, q.db, rev, true, 4, false, cross)
}

func TestAdviceWithholdsIncompleteImportedReviewAsAUnit(t *testing.T) {
	q := newQualificationFixture(t, nil)
	rev := acceptConflictFixture(t, q, q.review)
	counter := candidateEvidenceForTest(t, q.db, "Counterexample", "tool_result")
	extra := candidateEvidenceForTest(t, q.db, "Second counterexample", "tool_result")
	id := reconcileConflictFixture(t, q.db, rev.Scope, "ambiguous", q.source, counter, "supersedes", "supporting", false)
	spikeQuery(t, q.db, `MATCH (r:Memory {id:$review}),(e:Memory {id:$extra}) CREATE (r)-[:Evidence {kind:'contrary_claim',scope:$scope}]->(e);`, map[string]any{"review": id, "extra": extra, "scope": rev.Scope})
	requireAdviceConflicts(t, q.db, rev, false, 1, true)
	pairs, more, err := q.db.reviewConflicts(rev, protocol.TaskAdviceRequest{Scope: rev.Scope}, 2, forTaskAdvice)
	if err != nil || more || len(pairs) != 2 || pairs[0].SupportingID != q.source || pairs[1].SupportingID != q.source || pairs[0].ContraryID == pairs[1].ContraryID {
		t.Fatalf("incomplete ambiguous review: %+v %v %v", pairs, more, err)
	}
}

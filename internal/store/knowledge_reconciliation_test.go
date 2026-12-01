package store

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func revisionReview(scope, key, left, right, outcome, winner string) protocol.KnowledgeReconcileRequest {
	return protocol.KnowledgeReconcileRequest{Scope: scope, Key: key, Supporting: protocol.ReconciliationRevision{KnowledgeID: left, Revision: 1},
		Contrary: protocol.ReconciliationRevision{KnowledgeID: right, Revision: 1}, Outcome: outcome, SupersedingSide: winner,
		Text: "Compare the observed packaging results.", Author: "Operator", Rationale: "The checks cover different releases.", Source: "Review log"}
}

func TestReviewedRevisionConflictDispositions(t *testing.T) {
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	q := newQualificationFixture(t, nil)
	scope := q.review.Scope
	linux := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	dynamic := protocol.Condition{Field: "build.linkage", Op: "eq", Value: "dynamic-native"}
	putAdviceFixture(t, q.db, scope, "left-package", "Inspect the amethyst loader.", linux, q.source)
	putAdviceFixture(t, q.db, scope, "right-package", "Try the alternate amethyst layout.", dynamic, q.report)
	r := revisionReview(scope, "split", "left-package", "right-package", "different_contexts", "")
	write := func() string {
		t.Helper()
		record, err := q.db.ReconcileKnowledge(r)
		if err != nil || record.Replayed {
			t.Fatalf("record reconciliation: %+v, %v", record, err)
		}
		return record.ID
	}
	withdraw := func(id string) {
		t.Helper()
		if _, err := q.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, ID: id, Key: "withdraw-" + id}, Reason: "Review superseded", Source: "Operator"}); err != nil {
			t.Fatal(err)
		}
	}
	request := adviceRequest("amethyst")
	check := func(os, linkage, left, right string) {
		t.Helper()
		request.Context, request.ContextOrigins = protocol.TaskContext{}, map[string]protocol.ContextOrigin{}
		for field, value := range map[string]string{"target.os": os, "build.linkage": linkage} {
			if value != "" {
				request.Context[field] = value
				request.ContextOrigins[field] = protocol.ContextOrigin{Origin: "tool_result", Source: "Local inspection"}
			}
		}
		advice, err := q.db.TaskAdvice(request)
		if err != nil {
			t.Fatal(err)
		}
		items := map[string]protocol.AdviceItem{}
		for _, item := range advice.Items {
			items[item.KnowledgeID] = item
		}
		if items[r.Supporting.KnowledgeID].Disposition != left || items[r.Contrary.KnowledgeID].Disposition != right {
			t.Fatalf("task %s/%s: want %s/%s, got %+v", os, linkage, left, right, items)
		}
		for _, item := range items {
			for _, pair := range item.Conflicts {
				if pair.SupportingID != r.Supporting.KnowledgeID || pair.ContraryID != r.Contrary.KnowledgeID || pair.SupportingRevision != 1 || pair.ContraryRevision != 1 {
					t.Fatalf("lost a typed endpoint: %+v", pair)
				}
			}
		}
	}
	split := write()
	check("linux", "static", "recommended", "withheld")
	check("darwin", "dynamic-native", "withheld", "recommended")
	check("linux", "dynamic-native", "withheld", "withheld")
	check("linux", "", "withheld", "withheld")
	// The opposite side is independently inspected even when it has no
	// lexical overlap with the next task.
	request.Goal = "loader"
	request.Context = protocol.TaskContext{"target.os": "linux", "build.linkage": "dynamic-native"}
	request.ContextOrigins = map[string]protocol.ContextOrigin{"target.os": {Origin: "tool_result", Source: "Inspection"}, "build.linkage": {Origin: "tool_result", Source: "Inspection"}}
	packet, err := q.db.TaskAdvice(request)
	if err != nil || len(packet.Items) != 1 || packet.Items[0].Disposition != "withheld" || len(packet.Items[0].Conflicts) != 1 || packet.Items[0].Conflicts[0].ReviewID != split {
		t.Fatalf("missed unranked opposite: %+v, %v", packet, err)
	}
	request.Goal = "amethyst"
	raw := spikeQuery(t, q.db, "MATCH (v:LearningRevision {id:'right-package'}) RETURN v.payload;", nil)[0][0]
	spikeQuery(t, q.db, "MATCH (v:LearningRevision {id:'right-package'}) SET v.payload='{}';", nil)
	check("linux", "static", "withheld", "withheld")
	spikeQuery(t, q.db, "MATCH (v:LearningRevision {id:'right-package'}) SET v.payload=$raw;", map[string]any{"raw": raw})
	withdraw(split)
	r.Key, r.Outcome = "dispute", "disputed"
	disputed := write()
	check("linux", "dynamic-native", "withheld", "withheld")
	withdraw(disputed)
	for _, winner := range []string{"supporting", "contrary"} {
		r.Key, r.Outcome, r.SupersedingSide = winner, "supersedes", winner
		id := write()
		if winner == "supporting" {
			check("linux", "dynamic-native", "recommended", "withheld")
		} else {
			check("linux", "dynamic-native", "withheld", "recommended")
		}
		withdraw(id)
	}
	check("linux", "dynamic-native", "recommended", "recommended")
}

func TestRevisionReconciliationScopeReplayAndRollback(t *testing.T) {
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	q := newQualificationFixture(t, nil)
	scope := q.review.Scope
	match := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	putAdviceFixture(t, q.db, scope, "local", "Amethyst project package", match, q.source)
	putAdviceFixture(t, q.db, "global", "public", "Amethyst public package", match, "")
	read := func(scope string, include bool) protocol.TaskAdviceResult {
		t.Helper()
		req := adviceRequest("amethyst")
		req.Scope, req.IncludeGlobal = scope, include
		got, err := q.db.TaskAdvice(req)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	beforeB := read("project:B", true)
	beforeA := read(scope, false)
	r := revisionReview(scope, "review-global", "local", "public", "disputed", "")
	_, err := q.db.ReconcileKnowledge(r)
	requireCode(t, err, "NOT_FOUND")
	r.IncludeGlobal = true
	q.db.BeforeCommit = func() { panic("abort reconciliation") }
	func() {
		defer func() {
			if recover() != "abort reconciliation" {
				t.Fatal("did not reach precommit")
			}
		}()
		_, _ = q.db.ReconcileKnowledge(r)
	}()
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	requireSpikeRows(t, q.db, "MATCH ()-[c:LearningClaim]->() RETURN count(*);", nil, []any{int64(0)})
	requireSpikeRows(t, q.db, "MATCH (m:Memory {memory_type:'reconciliation'}) RETURN count(*);", nil, []any{int64(0)})
	requireSpikeRows(t, q.db, "MATCH (r:Receipt {key:'review-global'}) RETURN count(*);", nil, []any{int64(0)})
	w, err := q.db.ReconcileKnowledge(r)
	if err != nil {
		t.Fatal(err)
	}
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if retried, err := q.db.ReconcileKnowledge(r); err != nil || retried.ID != w.ID || !retried.Replayed {
		t.Fatalf("replay: %+v, %v", retried, err)
	}
	reused := r
	reused.Text = "New intent"
	_, err = q.db.ReconcileKnowledge(reused)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	a := read(scope, true)
	if len(a.Items) != 2 {
		t.Fatalf("expected local and public: %+v", a)
	}
	for _, item := range a.Items {
		if item.Disposition != "withheld" || len(item.Conflicts) != 1 || item.Conflicts[0].ReviewID != w.ID {
			t.Fatalf("project A ignored private dispute: %+v", a)
		}
	}
	if !reflect.DeepEqual(beforeA, read(scope, false)) || !reflect.DeepEqual(beforeB, read("project:B", true)) {
		t.Fatal("hidden claim affected another packet")
	}
	// Older raw reconciliations can also name a visible global Memory.
	// Seed a matching opaque ID as a legacy/imported dataset can do.
	spikeQuery(t, q.db, `CREATE (:Memory {id:'public',scope:'global',status:'active',memory_type:'lesson',text:'Public package',source:'Guide',recorded_at:'2026-01-01T00:00:00Z'});`, nil)
	old := reconcileConflictFixture(t, q.db, scope, "raw-review", "public", q.source, "disputed", "", true)
	a = read(scope, true)
	for _, item := range a.Items {
		if item.KnowledgeID == "public" {
			raw, err := json.Marshal(item.Conflicts)
			if err != nil {
				t.Fatal(err)
			}
			if len(item.Conflicts) != 2 || !(item.Conflicts[0].ReviewID == old || item.Conflicts[1].ReviewID == old) {
				t.Fatalf("legacy global claim lost: %s", raw)
			}
		}
	}
	if !reflect.DeepEqual(beforeB, read("project:B", true)) {
		t.Fatal("raw review leaked to B")
	}
	reused = r
	reused.Key = "stale"
	reused.Contrary.Revision = 2
	_, err = q.db.ReconcileKnowledge(reused)
	requireCode(t, err, "STALE_REVISION")
}

func TestDisjointReviewedContextsPermitNewReviewAndDoNotFollowNewOrdinal(t *testing.T) {
	q := newQualificationFixture(t, func(p *protocol.LearningSubmitRequest) {
		p.AppliesWhen = protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	})
	local := acceptConflictFixture(t, q, q.review)
	other := candidateEvidenceForTest(t, q.db, "A separate Darwin package", "tool_result")
	putAdviceFixture(t, q.db, local.Scope, "darwin-alternative", "Test on a different release.", protocol.Condition{Field: "target.os", Op: "eq", Value: "darwin"}, other)
	split := revisionReview(local.Scope, "split-platforms", local.KnowledgeID, "darwin-alternative", "different_contexts", "")
	event, err := q.db.ReconcileKnowledge(split)
	if err != nil {
		t.Fatal(err)
	}
	fields := protocol.PublicKnowledgeFields{KnowledgeKind: local.KnowledgeKind, Statement: "Check supported installations.",
		AppliesWhen: local.AppliesWhen, ExcludedWhen: []protocol.Condition{}, VerificationRecipe: []string{"Test an installed package."}, ApprovedSource: "Portable guide", Review: q.review.ReviewAttribution}
	pub := protocol.KnowledgePublicationPreviewRequest{Scope: local.Scope, KnowledgeID: local.KnowledgeID, ExpectedRevision: 1, PublicFields: fields}
	if _, err = q.db.PreviewKnowledgePublication(pub); err != nil {
		t.Fatalf("reviewed split blocked a new publication review: %v", err)
	}
	request := adviceRequest("package")
	legacy := reconcileConflictFixture(t, q.db, local.Scope, "legacy-winner", q.review.ProposalID, other, "supersedes", "supporting", false)
	pairs, more, err := q.db.reviewConflicts(local, request, 1, forTaskAdvice)
	if err != nil || !more || len(pairs) != 0 {
		t.Fatalf("two cleared reviews consumed one slot: %+v, %v, %v", pairs, more, err)
	}
	pairs, more, err = q.db.reviewConflicts(local, request, 2, forTaskAdvice)
	if err != nil || more || len(pairs) != 0 {
		t.Fatalf("two cleared reviews refused full budget: %+v, %v, %v", pairs, more, err)
	}
	if _, err := q.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: local.Scope, Key: "withdraw-raw", ID: legacy}, Source: "Operator", Reason: "Resolved"}); err != nil {
		t.Fatal(err)
	}

	base := protocol.KnowledgeBase{KnowledgeID: local.KnowledgeID, ExpectedRevision: 1}
	bundle, err := q.db.PrepareLearning(protocol.LearningPrepareRequest{Scope: local.Scope, ExperienceID: q.episode, Base: &base})
	if err != nil || bundle.Truncated {
		t.Fatalf("base: %+v, %v", bundle, err)
	}
	c := q.proposal
	c.Key, c.Statement, c.Base, c.SourceSnapshot = "edited", "Check the installation on the supported Linux release.", &base, bundle.SourceSnapshot
	proposal, err := q.db.SubmitLearning(c)
	if err != nil {
		t.Fatal(err)
	}
	change := protocol.KnowledgeReviseRequest{Scope: local.Scope, Key: "accept-edit", KnowledgeID: local.KnowledgeID, ExpectedRevision: 1, ProposalID: &proposal.ID, SourceSnapshot: bundle.SourceSnapshot, Review: q.review.ReviewAttribution}
	if _, err := q.db.ReviseKnowledge(change); err != nil {
		t.Fatalf("reviewed split blocked editing: %v", err)
	}
	next, err := q.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: local.Scope, KnowledgeID: local.KnowledgeID})
	if err != nil {
		t.Fatal(err)
	}
	pairs, more, err = q.db.reviewConflicts(next.Revision, protocol.TaskAdviceRequest{Scope: local.Scope}, 2, forTaskAdvice)
	if err != nil || more || len(pairs) != 0 {
		t.Fatalf("old conflict moved onto r2: %+v, %v, %v", pairs, more, err)
	}
	pairs, more, err = q.db.reviewConflicts(local, protocol.TaskAdviceRequest{Scope: local.Scope}, 2, forTaskAdvice)
	if err != nil || more || len(pairs) != 1 || pairs[0].ReviewID != event.ID {
		t.Fatalf("r1 lost its own history: %+v, %v, %v", pairs, more, err)
	}
}

func TestMalformedRevisionConflictDoesNotBreakAdvice(t *testing.T) {
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	q := newQualificationFixture(t, nil)
	match := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	putAdviceFixture(t, q.db, q.review.Scope, "seed", "Amethyst packaging", match, q.source)
	putAdviceFixture(t, q.db, q.review.Scope, "counterpart", "Different job", match, q.report)
	r := revisionReview(q.review.Scope, "review", "seed", "counterpart", "supersedes", "supporting")
	if _, err := q.db.ReconcileKnowledge(r); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []string{
		"MATCH (v:LearningRevision {id:'counterpart'}) SET v.revision=NULL;",
		"MATCH (v:LearningRevision {id:'counterpart'}) SET v.revision=1,v.knowledge_id='seed';",
	} {
		spikeQuery(t, q.db, mutate, nil)
		packet, err := q.db.TaskAdvice(adviceRequest("amethyst"))
		if err != nil || len(packet.Items) != 1 || packet.Items[0].Disposition != "withheld" || len(packet.Items[0].Conflicts) != 0 {
			t.Fatalf("malformed endpoint provoked advice or a partial pair: %+v, %v", packet, err)
		}
	}
	// A second, damaged contrary endpoint belongs to the same review.
	// Withholding the valid pair alone would omit part of that decision.
	spikeQuery(t, q.db, `MATCH (v:LearningRevision {id:'counterpart'}), (m:Memory {scope:$scope,memory_type:'reconciliation'})
SET v.knowledge_id='counterpart',v.revision=1
CREATE (bad:LearningRevision {scope:$scope,id:'broken-endpoint',knowledge_id:'broken-family'}),
(m)-[:LearningClaim {scope:$scope,side:'contrary'}]->(bad);`, map[string]any{"scope": q.review.Scope})
	packet, err := q.db.TaskAdvice(adviceRequest("amethyst"))
	if err != nil || len(packet.Items) != 1 || packet.Items[0].Disposition != "withheld" ||
		len(packet.Items[0].Conflicts) != 0 || len(packet.Items[0].ConflictIDs) != 0 {
		t.Fatalf("partial review escaped as a complete pair: %+v, %v", packet, err)
	}
}

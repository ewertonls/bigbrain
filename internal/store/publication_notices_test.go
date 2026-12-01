package store

import (
	"reflect"
	"slices"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestPrivatePublicationNoticePaginationAndAtomicity(t *testing.T) {
	q := newQualificationFixture(t, nil)
	v := acceptConflictFixture(t, q, q.review)
	draft := consolidateForTest(t, q.db, protocol.ConsolidateRequest{Scope: v.Scope, Key: "text-proposal", EvidenceIDs: []string{q.source}})
	raw, err := q.db.Publish(protocol.PublishRequest{Scope: v.Scope, ProposalID: draft.ID, Key: "text-approval", Approve: true,
		Text: "Check the package after moving it.", Source: "Public documentation"})
	if err != nil {
		t.Fatal(err)
	}
	// Distinct public tables can contain the same imported opaque ID. Each
	// publication needs its own notice and withdrawal semantics.
	putAdviceFixture(t, q.db, "global", raw.ID, "Inspect the installed application", q.proposal.AppliesWhen, "")
	spikeQuery(t, q.db, "MATCH (a:LearningRevision {id:$public}), (v:LearningRevision {id:$private}) CREATE (a)-[:LearningPublication {scope:$scope}]->(v);",
		map[string]any{"public": raw.ID, "private": v.KnowledgeID, "scope": v.Scope})
	read := func(scope, cursor string, limit int) protocol.PublicationNoticesResult {
		t.Helper()
		page, err := q.db.PublicationNotices(protocol.PublicationNoticesRequest{Scope: scope, After: cursor, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	change := protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: v.Scope, Key: "source-retracted", ID: q.source},
		Reason: "Wrong artifact", Source: "Private trial"}
	q.db.BeforeCommit = func() { panic("interrupt notice") }
	func() {
		defer func() {
			if recover() != "interrupt notice" {
				t.Fatal("invalidation did not reach the precommit boundary")
			}
		}()
		_, _ = q.db.Invalidate(change)
	}()
	q.db.BeforeCommit = nil
	if page := read(v.Scope, "", 10); len(page.Notices) != 0 {
		t.Fatalf("uncommitted notices: %+v", page)
	}
	requireSpikeRows(t, q.db, "MATCH (n:Memory {id:$id}) RETURN n.status;", map[string]any{"id": q.source}, []any{"active"})
	if _, err := q.db.Invalidate(change); err != nil {
		t.Fatal(err)
	}
	requireSpikeRows(t, q.db, "MATCH (v:LearningRevision {id:$id}) RETURN v.material_stale;", map[string]any{"id": v.KnowledgeID}, []any{true})
	if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: v.Scope, Key: "erase-source", ID: q.source}); err != nil {
		t.Fatal(err)
	}
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if replay, err := q.db.Invalidate(change); err != nil || !replay.Replayed {
		t.Fatalf("invalidation replay: %+v, %v", replay, err)
	}
	first := read(v.Scope, "", 1)
	second := read(v.Scope, first.NextCursor, 1)
	if len(first.Notices) != 1 || first.NextCursor == "" || len(second.Notices) != 1 || second.NextCursor != "" ||
		first.Notices[0] != (protocol.PublicationNotice{PublicationID: raw.ID, PublicationKind: "knowledge_revision"}) ||
		second.Notices[0] != (protocol.PublicationNotice{PublicationID: raw.ID, PublicationKind: "lesson"}) {
		t.Fatalf("notice pages: %+v, %+v", first, second)
	}
	if page := read("project:B", "", 10); len(page.Notices) != 0 || page.NextCursor != "" {
		t.Fatalf("foreign notices: %+v", page)
	}
	if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: "global", Key: "withdraw-text", ID: raw.ID}); err != nil {
		t.Fatal(err)
	}
	if page := read(v.Scope, "", 10); !reflect.DeepEqual(page.Notices, first.Notices) {
		t.Fatalf("legacy withdrawal removed wrong notice: %+v", page)
	}
	if _, err := q.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: "global", Key: "withdraw-revision", ID: raw.ID}); err != nil {
		t.Fatal(err)
	}
	if page := read(v.Scope, "", 10); len(page.Notices) != 0 {
		t.Fatalf("withdrawn publication remains in notices: %+v", page)
	}
}

func TestNoticeMigrationDetectsPartialLegacyErasure(t *testing.T) {
	q := newQualificationFixture(t, nil)
	scope := q.review.Scope
	publications := make([]protocol.PublicationNotice, 0, 3)
	for _, body := range []protocol.ConsolidateRequest{
		{Scope: scope, Key: "all-erased", EvidenceIDs: []string{q.source}},
		{Scope: scope, Key: "part-erased", EvidenceIDs: []string{q.source, q.report}, ExternalProposal: &protocol.ExternalProposal{
			Text: "Inspect the relocated program.", AppliesWhen: "Main binary and library", Rationale: "Installation checks", Producer: "Release reviewer"}},
		{Scope: scope, Key: "orphan", EvidenceIDs: []string{q.report}},
		{Scope: scope, Key: "intact", EvidenceIDs: []string{q.report}},
	} {
		proposal := consolidateForTest(t, q.db, body)
		public, err := q.db.Publish(protocol.PublishRequest{Scope: scope, Key: "publish-" + body.Key, ProposalID: proposal.ID,
			Approve: true, Text: "Check the installed package.", Source: "Public package guide"})
		if err != nil {
			t.Fatal(err)
		}
		if body.Key == "orphan" {
			if err := q.db.deleteMemory(scope, proposal.ID); err != nil {
				t.Fatal(err)
			}
		}
		if body.Key != "intact" {
			publications = append(publications, protocol.PublicationNotice{PublicationID: public.ID, PublicationKind: "lesson"})
		}
	}
	// Reproduce the v15 state after source erasure. The publication and
	// consolidate receipt survive, with the deleted citation detached.
	if err := q.db.deleteMemory(scope, q.source); err != nil {
		t.Fatal(err)
	}
	if err := q.db.backfillPublicationNotices(); err != nil {
		t.Fatal(err)
	}
	got, err := q.db.PublicationNotices(protocol.PublicationNoticesRequest{Scope: scope, Limit: 10})
	if err != nil || len(got.Notices) != len(publications) {
		t.Fatalf("notices from detached originals: %+v, %v", got, err)
	}
	for _, expected := range publications {
		if !slices.Contains(got.Notices, expected) {
			t.Fatalf("missing notice: %+v", expected)
		}
	}
}

func TestLegacyPublishAfterSourceInvalidation(t *testing.T) {
	q := newQualificationFixture(t, nil)
	scope := q.review.Scope
	proposal := consolidateForTest(t, q.db, protocol.ConsolidateRequest{Scope: scope, Key: "prior-proposal", EvidenceIDs: []string{q.source}})
	_, err := q.db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: scope, Key: "prior-loss", ID: q.source}, Reason: "Evidence retracted", Source: "Trial"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := q.db.Publish(protocol.PublishRequest{Scope: scope, Key: "later-publication", ProposalID: proposal.ID, Approve: true, Text: "Inspect installed artifact.", Source: "Public guide"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := q.db.PublicationNotices(protocol.PublicationNoticesRequest{Scope: scope, Limit: 10})
	want := []protocol.PublicationNotice{{PublicationID: result.ID, PublicationKind: "lesson"}}
	if err != nil || !reflect.DeepEqual(got.Notices, want) {
		t.Fatalf("pre-existing retraction: %+v, %v", got, err)
	}
}

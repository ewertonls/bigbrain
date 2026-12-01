package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestStructuredPublicationBindsApprovalAndPrivateDerivation(t *testing.T) {
	q := newQualificationFixture(t, nil)
	local, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	fields := protocol.PublicKnowledgeFields{
		KnowledgeKind: "warning", Statement: "Check the installed library before releasing the package.",
		AppliesWhen:        protocol.Condition{Field: "build.linkage", Op: "eq", Value: "dynamic-native"},
		ExcludedWhen:       []protocol.Condition{{Field: "target.os", Op: "eq", Value: "windows"}},
		VerificationRecipe: []string{"Launch the installed package."}, ApprovedSource: "Portable package check, section 2",
		Review: protocol.ReviewAttribution{Reviewer: "package-editor", PolicyVersion: "release-v1", ReviewedAt: "2026-11-30T12:00:00Z"},
	}
	req := protocol.KnowledgePublicationPreviewRequest{Scope: q.review.Scope, KnowledgeID: local.ID, ExpectedRevision: 1, PublicFields: fields}
	preview, err := q.db.PreviewKnowledgePublication(req)
	if err != nil || !reflect.DeepEqual(preview.PublicFields, fields) {
		t.Fatalf("explicit public fields: %+v, %v", preview, err)
	}
	approve := protocol.KnowledgePublishRequest{Scope: req.Scope, Key: "public-review", KnowledgeID: local.ID, ExpectedRevision: 1,
		PublicFields: fields, SourceSnapshot: preview.SourceSnapshot}
	_, err = q.db.PublishKnowledge(approve)
	requireCode(t, err, "REVIEW_REQUIRED")
	if err := os.WriteFile(filepath.Join(filepath.Dir(q.path), "publication-policy.json"),
		[]byte(`{"policy_version":"release-v1","grants":[{"scope":"project:A","reviewer":"package-editor","reviewer_origin":"human","knowledge_kinds":["warning"]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	// Changing a public field or an effective source after review requires
	// a fresh preview, even while the expected private head remains current.
	edited := approve
	edited.PublicFields.ApprovedSource = "Different public citation"
	_, err = q.db.PublishKnowledge(edited)
	requireCode(t, err, "STALE_SNAPSHOT")
	_, err = q.db.RecordAttempt(protocol.AttemptRecordRequest{Scope: req.Scope, Key: "recheck", ExperienceID: q.episode,
		Approach: "Inspect the relocated installation again", EvidenceIDs: []string{q.source}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.db.PublishKnowledge(approve)
	requireCode(t, err, "STALE_SNAPSHOT")
	preview, err = q.db.PreviewKnowledgePublication(req)
	if err != nil || preview.SourceSnapshot == approve.SourceSnapshot {
		t.Fatalf("new source snapshot: %+v, %v", preview, err)
	}
	approve.SourceSnapshot = preview.SourceSnapshot
	q.db.BeforeCommit = func() { panic("interrupted publication") }
	func() {
		defer func() {
			if recover() != "interrupted publication" {
				t.Fatal("failed to reach publication precommit")
			}
		}()
		_, _ = q.db.PublishKnowledge(approve)
	}()
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	for _, query := range []string{
		"MATCH (h:LearningHead {scope:'global'}) RETURN count(*);",
		"MATCH (v:LearningRevision {scope:'global'}) RETURN count(*);",
		"MATCH ()-[d:LearningPublication]->() RETURN count(*);",
		"MATCH (r:Receipt {key:'public-review'}) RETURN count(*);",
	} {
		requireSpikeRows(t, q.db, query, nil, []any{int64(0)})
	}

	public, err := q.db.PublishKnowledge(approve)
	if err != nil || public.Replayed || public.ID == local.ID {
		t.Fatalf("publication: %+v, %v", public, err)
	}
	params := map[string]any{"id": public.ID, "origin": local.ID}
	requireSpikeRows(t, q.db, "MATCH (:LearningRevision {scope:'global',id:$id})-[d:LearningPublication]->(v:LearningRevision {id:$origin}) RETURN d.scope,v.scope,v.revision;", params, []any{req.Scope, req.Scope, int64(1)})
	requireSpikeRows(t, q.db, "MATCH (:LearningRevision {id:$id})-[:LearningSupport]->(:Memory) RETURN count(*);", map[string]any{"id": public.ID}, []any{int64(0)})
	read := protocol.KnowledgeReadRequest{Scope: "project:B", KnowledgeID: public.ID, IncludeGlobal: true}
	view := func() []byte {
		t.Helper()
		k, err := q.db.ReadKnowledge(read)
		if err != nil || k.SupportStatus != "current" || k.Revision.Review != fields.Review {
			t.Fatalf("public proof: %+v, %v", k, err)
		}
		raw, err := json.Marshal(k)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{local.ID, q.episode, q.source, q.contrary, q.review.ProposalID, approve.SourceSnapshot, q.proposal.Producer.Source, req.Scope} {
			if bytes.Contains(raw, []byte(private)) {
				t.Fatalf("private material %q escaped into the public read", private)
			}
		}
		return raw
	}
	before := view()
	if _, err := q.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: req.Scope, Key: "erase-local", ID: local.ID}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(q.path), "publication-policy.json"),
		[]byte(`{"policy_version":"release-v2","grants":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	requireSpikeRows(t, q.db, "MATCH ()-[d:LearningPublication]->() RETURN count(*);", nil, []any{int64(0)})
	if !bytes.Equal(before, view()) {
		t.Fatal("removing the private derivation changed the public result")
	}
	if got, err := q.db.PublishKnowledge(approve); err != nil || !got.Replayed || got.ID != public.ID {
		t.Fatalf("lost acknowledgement: %+v, %v", got, err)
	}
}

func TestPublicationTracksPrivateReviewOfPublicCounterpart(t *testing.T) {
	q := newQualificationFixture(t, nil)
	local := acceptConflictFixture(t, q, q.review)
	const other = "public-counterpart"
	putAdviceFixture(t, q.db, "global", other, "Inspect the installed application", q.proposal.AppliesWhen, "")
	fields := protocol.PublicKnowledgeFields{KnowledgeKind: local.KnowledgeKind, Statement: local.Statement, AppliesWhen: local.AppliesWhen,
		ExcludedWhen: local.ExcludedWhen, VerificationRecipe: local.VerificationRecipe, ApprovedSource: "Portable package trial", Review: local.Review}
	request := protocol.KnowledgePublicationPreviewRequest{Scope: local.Scope, KnowledgeID: local.KnowledgeID, ExpectedRevision: 1, PublicFields: fields}
	before, err := q.db.PreviewKnowledgePublication(request)
	if err != nil {
		t.Fatal(err)
	}
	r := revisionReview(local.Scope, "compare-public", local.KnowledgeID, other, "supersedes", "supporting")
	r.IncludeGlobal = true
	comparison, err := q.db.ReconcileKnowledge(r)
	if err != nil {
		t.Fatal(err)
	}
	after, err := q.db.PreviewKnowledgePublication(request)
	if err != nil || before.SourceSnapshot == after.SourceSnapshot {
		t.Fatalf("review of public counterpart did not change the preview: %+v, %v", after, err)
	}
	localBundle := relatedForTest(t, q.db, local.Scope, nil, &protocol.KnowledgeBase{KnowledgeID: local.KnowledgeID, ExpectedRevision: 1})
	raw, err := json.Marshal(localBundle)
	if err != nil || localBundle[comparison.ID]["supporting_revision_id"] != local.KnowledgeID || localBundle[comparison.ID]["contrary_revision_id"] != nil || bytes.Contains(raw, []byte(other)) {
		t.Fatalf("private bundle revealed an unselected public endpoint: %s, %v", raw, err)
	}
	publish := protocol.KnowledgePublishRequest{Scope: local.Scope, Key: "save-public", KnowledgeID: local.KnowledgeID,
		ExpectedRevision: 1, SourceSnapshot: before.SourceSnapshot, PublicFields: fields}
	_, err = q.db.PublishKnowledge(publish)
	requireCode(t, err, "STALE_SNAPSHOT")
	r.Key, r.Outcome, r.SupersedingSide = "dispute-public", "disputed", ""
	if _, err := q.db.ReconcileKnowledge(r); err != nil {
		t.Fatal(err)
	}
	_, err = q.db.PreviewKnowledgePublication(request)
	requireCode(t, err, "REVIEW_REQUIRED")
	publish.SourceSnapshot = after.SourceSnapshot
	_, err = q.db.PublishKnowledge(publish)
	requireCode(t, err, "REVIEW_REQUIRED")
}

package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func procedurePublicationFixture(t *testing.T) (qualificationFixture, protocol.KnowledgePublishRequest) {
	t.Helper()
	q := pendingProcedure(t)
	grantProcedure(t, q)
	local, err := q.db.QualifyKnowledge(q.review)
	if err != nil {
		t.Fatal(err)
	}
	public := protocol.PublicKnowledgeFields{KnowledgeKind: "procedure", Statement: "Inspect the portable package", ApprovedSource: "Portable checklist, edition two",
		AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{},
		VerificationRecipe: []string{"Inspect the report for {{package}}."},
		Review:             protocol.ReviewAttribution{Reviewer: "portable-editor", PolicyVersion: "portable-v1", ReviewedAt: "2026-12-01T12:00:00Z"},
		Procedure: &protocol.Procedure{SourceExample: "The sample package produced two report entries.",
			Parameters: []protocol.ProcedureParameter{{Name: "package", Type: "string", Description: "Package under review"}},
			Steps:      []protocol.ProcedureStep{{Action: "Inspect {{package}}", ExpectedObservation: "Two report entries.", StopWhen: "The report is empty.", OnFailure: "Record the empty report."}},
			ExitChecks: []string{"Compare the report with the release manifest."}}}
	preview := protocol.KnowledgePublicationPreviewRequest{Scope: q.review.Scope, KnowledgeID: local.ID, ExpectedRevision: 1, PublicFields: public}
	_, err = q.db.PreviewKnowledgePublication(preview)
	requireCode(t, err, "INVALID_REQUEST")
	b, err := q.db.PreviewProcedurePublication(preview)
	if err != nil || !reflect.DeepEqual(public, b.PublicFields) {
		t.Fatalf("portable preview: %+v %v", b, err)
	}
	r := protocol.KnowledgePublishRequest{Scope: preview.Scope, Key: "release-portable-check", KnowledgeID: local.ID, ExpectedRevision: 1, SourceSnapshot: b.SourceSnapshot, PublicFields: public}
	_, err = q.db.PublishKnowledge(r)
	requireCode(t, err, "INVALID_REQUEST")
	_, err = q.db.PublishProcedure(r)
	requireCode(t, err, "REVIEW_REQUIRED")
	if err := os.WriteFile(filepath.Join(filepath.Dir(q.path), "publication-policy.json"), []byte(`{"policy_version":"portable-v1","grants":[{"scope":"project:A","reviewer":"portable-editor","reviewer_origin":"human","knowledge_kinds":["procedure"]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	return q, r
}

func TestPublicProcedureProjectionSurvivesOriginAndWithdraws(t *testing.T) {
	q, r := procedurePublicationFixture(t)
	edited := r
	other := *r.PublicFields.Procedure
	other.SourceExample = "An independently edited example."
	edited.PublicFields.Procedure = &other
	_, err := q.db.PublishProcedure(edited)
	requireCode(t, err, "STALE_SNAPSHOT")
	q.db.BeforeCommit = func() { panic("before public procedure commit") }
	func() {
		defer func() {
			if recover() != "before public procedure commit" {
				t.Fatal("did not interrupt the complete publication")
			}
		}()
		_, _ = q.db.PublishProcedure(r)
	}()
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	for _, query := range []string{"MATCH(a:LearningPublicApproval) RETURN count(*);", "MATCH(h:LearningHead {scope:'global'}) RETURN count(*);", "MATCH(w:Receipt {operation:'procedure-publish-v1'}) RETURN count(*);"} {
		requireSpikeRows(t, q.db, query, nil, []any{int64(0)})
	}
	w, err := q.db.PublishProcedure(r)
	if err != nil || w.ID == r.KnowledgeID || w.Replayed {
		t.Fatalf("published: %+v %v", w, err)
	}
	_, err = q.db.PublishProcedure(edited)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	read := protocol.KnowledgeReadRequest{Scope: "project:B", KnowledgeID: w.ID}
	_, err = q.db.ReadKnowledge(read)
	requireCode(t, err, "NOT_FOUND")
	read.IncludeGlobal = true
	view := func() []byte {
		t.Helper()
		v, err := q.db.ReadKnowledge(read)
		if err != nil || v.Review == nil || v.SupportStatus != "current" || !reflect.DeepEqual(v.Revision.Procedure, r.PublicFields.Procedure) || v.Revision.Review != r.PublicFields.Review {
			t.Fatalf("published view: %+v %v", v, err)
		}
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{r.Scope, r.KnowledgeID, r.SourceSnapshot, q.episode, q.contrary, q.source, q.review.ProposalID, q.proposal.Procedure.SourceExample, q.proposal.Procedure.Steps[0].Action, q.proposal.Producer.Source, q.review.Reviewer} {
			if bytes.Contains(raw, []byte(private)) {
				t.Fatalf("private field leaked: %q", private)
			}
		}
		return raw
	}
	before := view()
	task := adviceRequest("portable package")
	task.Scope, task.IncludeGlobal = "project:B", true
	legacy, err := q.db.TaskAdvice(task)
	if err != nil || len(legacy.Items) != 0 {
		t.Fatalf("legacy transfer included procedure: %+v %v", legacy, err)
	}
	inputs := protocol.ProcedureBindings{"package": "public-package"}
	structured := protocol.ProcedureAdviceRequest{TaskAdviceRequest: task, ProcedureParameters: &inputs}
	packet, err := q.db.ProcedureAdvice(structured)
	if err != nil || len(packet.Items) != 1 || packet.Items[0].Disposition != "recommended" || packet.Items[0].KnowledgeID != w.ID || !reflect.DeepEqual(packet.Items[0].Procedure, r.PublicFields.Procedure) {
		t.Fatalf("portable advice: %+v %v", packet, err)
	}
	delete(inputs, "package")
	conditional, err := q.db.ProcedureAdvice(structured)
	if err != nil || len(conditional.Items) != 1 || conditional.Items[0].Disposition != "conditional" || conditional.Items[0].Procedure != nil {
		t.Fatalf("missing parameter: %+v %v", conditional, err)
	}
	foreign := protocol.MemoryWriteRequest{Scope: "project:B", ID: w.ID, Key: "withdraw-as-target"}
	_, err = q.db.DeleteKnowledge(foreign)
	requireCode(t, err, "NOT_FOUND")
	if _, err := q.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: r.Scope, ID: r.KnowledgeID, Key: "erase-private-origin"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: r.Scope, ID: q.review.ProposalID, Key: "erase-private-proposal"}); err != nil {
		t.Fatal(err)
	}
	q.db.Close()
	q.db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	if !bytes.Equal(before, view()) {
		t.Fatal("private erasure changed the public bytes")
	}
	if replay, err := q.db.PublishProcedure(r); err != nil || !replay.Replayed || replay.ID != w.ID {
		t.Fatalf("publication replay: %+v %v", replay, err)
	}
	if _, err := q.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: "global", ID: w.ID, Key: "withdraw-public"}); err != nil {
		t.Fatal(err)
	}
	_, err = q.db.ReadKnowledge(read)
	requireCode(t, err, "NOT_FOUND")
	_, err = q.db.PublishProcedure(r)
	requireCode(t, err, "RESOURCE_DELETED")
	_, err = q.db.PublishProcedure(edited)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	requireSpikeRows(t, q.db, "MATCH(a:LearningPublicApproval) RETURN count(*);", nil, []any{int64(0)})
}

func TestPublicProcedureIntegrityAndPartialImportWithdrawal(t *testing.T) {
	q, r := procedurePublicationFixture(t)
	w, err := q.db.PublishProcedure(r)
	if err != nil {
		t.Fatal(err)
	}
	params := map[string]any{"id": w.ID}
	raw := spikeQuery(t, q.db, "MATCH(v:LearningRevision{id:$id}) RETURN v.payload;", params)[0][0].(string)
	a := spikeQuery(t, q.db, "MATCH(a:LearningPublicApproval{id:$id}) RETURN a.payload,a.digest;", params)[0]
	read := protocol.KnowledgeReadRequest{Scope: "global", KnowledgeID: w.ID}
	var relabeled protocol.KnowledgeRevision
	if err := json.Unmarshal([]byte(raw), &relabeled); err != nil {
		t.Fatal(err)
	}
	relabeled.KnowledgeKind, relabeled.Procedure = "warning", nil
	relabelRaw, err := protocol.CanonicalLearningJSON(relabeled)
	if err != nil {
		t.Fatal(err)
	}
	task := adviceRequest("portable package")
	task.Scope, task.IncludeGlobal = "project:B", true
	structured := protocol.ProcedureAdviceRequest{TaskAdviceRequest: task, ProcedureParameters: &protocol.ProcedureBindings{"package": "target"}}
	// A private-style approval cannot act as an additional authority over
	// a public revision. All read paths must reject this contradictory row.
	spikeQuery(t, q.db, "CREATE (:LearningReview{id:$id,scope:'global',decision:'accept',procedure_digest:'damaged'});", params)
	conflicted, err := q.db.ProcedureAdvice(structured)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicted.Items) != 1 || conflicted.Items[0].Disposition != "withheld" || conflicted.Items[0].Procedure != nil {
		t.Fatalf("contradictory approval: %+v", conflicted)
	}
	checked, err := q.db.ReadKnowledge(read)
	if err != nil || checked.Revision.Procedure != nil || checked.Review != nil || checked.SupportStatus != "unknown" {
		t.Fatalf("contradictory exact read: %+v %v", checked, err)
	}
	spikeQuery(t, q.db, "MATCH(a:LearningReview{id:$id,scope:'global'}) DELETE a;", params)
	for _, tc := range []struct {
		marker                    bool
		payload, approval, digest string
	}{
		{true, strings.Replace(raw, "The report is empty.", "Unreviewed stop action.", 1), a[0].(string), a[1].(string)},
		{true, raw, strings.Replace(a[0].(string), r.PublicFields.Review.Reviewer, "another editor", 1), a[1].(string)},
		{true, raw, a[0].(string), strings.Repeat("f", 64)},
		{false, raw, a[0].(string), a[1].(string)},
		{false, string(relabelRaw), a[0].(string), a[1].(string)},
	} {
		params["marker"], params["raw"], params["approval"], params["digest"] = tc.marker, tc.payload, tc.approval, tc.digest
		spikeQuery(t, q.db, `MATCH(v:LearningRevision{id:$id}),(a:LearningPublicApproval{id:$id})
SET v.is_procedure=$marker,v.payload=$raw,a.payload=$approval,a.digest=$digest;`, params)
		k, err := q.db.ReadKnowledge(read)
		if err != nil || k.Revision.Procedure != nil || k.SupportStatus != "unknown" || k.Review != nil || k.Revision.Statement != "" {
			t.Fatalf("damaged public record: %+v %v", k, err)
		}
		legacy, err := q.db.TaskAdvice(task)
		if err != nil || len(legacy.Items) != 0 {
			t.Fatalf("damaged procedure in legacy packet: %+v %v", legacy, err)
		}
		got, err := q.db.ProcedureAdvice(structured)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range got.Items {
			if item.Disposition != "withheld" || item.Procedure != nil || item.Statement != "" {
				t.Fatalf("damaged procedure admitted: %+v", item)
			}
		}
	}
	spikeQuery(t, q.db, "MATCH(v:LearningRevision{id:$id}) DETACH DELETE v;", params)
	if _, err := q.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: "global", ID: w.ID, Key: "remove-partial"}); err != nil {
		t.Fatal(err)
	}
	_, err = q.db.PublishProcedure(r)
	requireCode(t, err, "RESOURCE_DELETED")
}

func TestPublicProcedureMigrationDoesNotApproveV19Imports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v19.lbug")
	db := openLearningSpikeDB(t, path)
	for _, migration := range migrations[:19] {
		for _, stmt := range migration {
			spikeQuery(t, db, stmt, nil)
		}
	}
	spikeQuery(t, db, "MATCH(s:BigBrainSchema) SET s.version='19';", nil)
	condition := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	putAdviceFixture(t, db, "global", "old-warning", "A published warning", condition, "")
	putAdviceFixture(t, db, "global", "unreviewed", "An imported procedure", condition, "")
	row := spikeQuery(t, db, "MATCH(v:LearningRevision{id:'unreviewed'}) RETURN v.payload;", nil)[0]
	var imported protocol.KnowledgeRevision
	if err := json.Unmarshal([]byte(row[0].(string)), &imported); err != nil {
		t.Fatal(err)
	}
	imported.KnowledgeKind = "procedure"
	imported.Procedure = &protocol.Procedure{Parameters: []protocol.ProcedureParameter{}, Steps: []protocol.ProcedureStep{{Action: "Inspect", ExpectedObservation: "Ready", StopWhen: "Interrupted", OnFailure: "Report"}}, SourceExample: "Example output", ExitChecks: []string{"Confirm"}}
	raw, err := protocol.CanonicalLearningJSON(imported)
	if err != nil {
		t.Fatal(err)
	}
	spikeQuery(t, db, "MATCH(v:LearningRevision{id:'unreviewed'}) SET v.payload=$raw,v.is_procedure=true;", map[string]any{"raw": string(raw)})
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	legacy, err := db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: "global", KnowledgeID: "old-warning"})
	if err != nil || legacy.SupportStatus != "current" || legacy.Revision.Statement != "A published warning" {
		t.Fatalf("legacy global read: %+v %v", legacy, err)
	}
	blocked, err := db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: "global", KnowledgeID: "unreviewed"})
	if err != nil || blocked.SupportStatus != "unknown" || blocked.Review != nil || blocked.Revision.Procedure != nil {
		t.Fatalf("imported procedure acquired approval: %+v %v", blocked, err)
	}
	requireSpikeRows(t, db, "MATCH(a:LearningPublicApproval) RETURN count(*);", nil, []any{int64(0)})
}

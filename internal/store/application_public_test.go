package store

import (
	"encoding/json"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestApplicationExactPublicOwnershipAndTombstones(t *testing.T) {
	f := newApplicationFixture(t)
	const public = "public-package"
	putAdviceFixture(t, f.db, "global", public, "Inspect the installed artifact", protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, "")
	r := f.use
	r.Key, r.KnowledgeID, r.KnowledgeScope = "public-use", public, "global"
	private := r
	private.KnowledgeScope = ""
	_, err := f.db.RecordApplication(private)
	requireCode(t, err, "NOT_FOUND")
	private.KnowledgeScope, private.KnowledgeID = "global", f.use.KnowledgeID
	_, err = f.db.RecordApplication(private)
	requireCode(t, err, "NOT_FOUND")
	spikeQuery(t, f.db, `MATCH(v:LearningRevision{id:$id}) SET v.required_support=NULL;`, map[string]any{"id": public})
	_, err = f.db.RecordApplication(r)
	requireCode(t, err, "REVIEW_REQUIRED")
	spikeQuery(t, f.db, `MATCH(v:LearningRevision{id:$id}) SET v.required_support=0;`, map[string]any{"id": public})
	seen, err := f.db.RecordApplication(r)
	if err != nil {
		t.Fatal(err)
	}
	requireSpikeRows(t, f.db, `MATCH(a:LearningApplication {application_id:$id}) RETURN a.scope,a.knowledge_scope,a.knowledge_id,a.knowledge_revision;`, map[string]any{"id": r.ApplicationID}, []any{r.Scope, "global", public, int64(1)})
	changed := r
	changed.KnowledgeScope = ""
	_, err = f.db.RecordApplication(changed)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")

	// The next head is an independently reviewed ordinal. A target may record
	// completion of a historical action against exactly the ordinal it saw.
	first, err := f.db.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: "global", KnowledgeID: public})
	if err != nil {
		t.Fatal(err)
	}
	next := first.Revision
	next.Revision = 2
	raw, err := protocol.CanonicalLearningJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	spikeQuery(t, f.db, `MATCH(h:LearningHead{scope:'global',knowledge_id:$id}),(v:LearningRevision{id:$id})
SET h.revision=2,v.lifecycle='superseded' CREATE (:LearningRevision{id:'approved-r2',scope:'global',knowledge_id:$id,revision:2,lifecycle:'qualified',required_support:0,payload:$payload});`, map[string]any{"id": public, "payload": string(raw)})
	apply := r
	apply.Key, apply.PreviousEventID, apply.State = "public-applied", &seen.ID, "applied"
	failed := apply
	failed.KnowledgeID, failed.KnowledgeScope = f.use.KnowledgeID, ""
	_, err = f.db.RecordApplication(failed)
	requireCode(t, err, "INVALID_REQUEST")
	failed = apply
	failed.KnowledgeRevision = 2
	_, err = f.db.RecordApplication(failed)
	requireCode(t, err, "INVALID_REQUEST")
	applied, err := f.db.RecordApplication(apply)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.DeleteKnowledge(protocol.MemoryWriteRequest{Scope: "global", ID: public, Key: "retire-public"})
	if err != nil {
		t.Fatal(err)
	}
	f.db.Close()
	f.db = openTestStoreWithMaxDBSize(t, f.path, raceSafeMaxDBSize)
	read, err := f.db.ReadApplication(protocol.ApplicationReadRequest{Scope: r.Scope, ApplicationID: r.ApplicationID})
	if err != nil || len(read.Events) != 2 {
		t.Fatalf("local history: %+v, %v", read, err)
	}
	for _, event := range read.Events {
		if event.Scope != r.Scope || event.KnowledgeScope != "global" || event.KnowledgeRevision != 1 || event.KnowledgeID != public {
			t.Fatalf("changed target: %+v", event)
		}
	}
	_, err = f.db.ReadApplication(protocol.ApplicationReadRequest{Scope: "project:B", EventID: applied.ID})
	requireCode(t, err, "NOT_FOUND")
	if replay, err := f.db.RecordApplication(apply); err != nil || !replay.Replayed || replay.ID != applied.ID {
		t.Fatalf("history replay after deletion: %+v %v", replay, err)
	}
	if _, err := f.db.Delete(protocol.MemoryWriteRequest{Scope: r.Scope, Key: "delete-target", ID: r.ExperienceID}); err != nil {
		t.Fatal(err)
	}
	_, err = f.db.RecordApplication(apply)
	requireCode(t, err, "RESOURCE_DELETED")
	failed = apply
	failed.KnowledgeScope = ""
	_, err = f.db.RecordApplication(failed)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
}

func TestApplicationV16LocalReceiptAndTransition(t *testing.T) {
	f := newApplicationFixture(t)
	seen, err := f.db.RecordApplication(f.use)
	if err != nil {
		t.Fatal(err)
	}
	requireSpikeRows(t, f.db, `MATCH(r:Receipt{key:$key}) RETURN r.operation;`, map[string]any{"key": f.use.Key}, []any{"application-record-v1"})
	before := spikeQuery(t, f.db, `MATCH(e:LearningApplicationEvent{id:$id}) RETURN e.payload;`, map[string]any{"id": seen.ID})[0][0].(string)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(before), &fields); err != nil {
		t.Fatal(err)
	}
	if _, added := fields["knowledge_scope"]; added {
		t.Fatal("new field emitted in historical local event")
	}
	// Restore the physical v16 catalog. Until v17, every app could only
	// point to a reviewed revision in the project which recorded the app.
	spikeQuery(t, f.db, "ALTER TABLE LearningApplication DROP knowledge_scope;", nil)
	spikeQuery(t, f.db, "MATCH(s:BigBrainSchema) SET s.version='16';", nil)
	f.db.Close()
	f.db = openTestStoreWithMaxDBSize(t, f.path, raceSafeMaxDBSize)
	requireSpikeRows(t, f.db, `MATCH(a:LearningApplication{application_id:$id}) RETURN a.knowledge_scope;`, map[string]any{"id": f.use.ApplicationID}, []any{nil})
	requireSpikeRows(t, f.db, `MATCH(e:LearningApplicationEvent{id:$id}) RETURN e.payload;`, map[string]any{"id": seen.ID}, []any{before})
	seenAgain, err := f.db.RecordApplication(f.use)
	if err != nil || !seenAgain.Replayed || seenAgain.ID != seen.ID {
		t.Fatalf("migrated replay: %+v %v", seenAgain, err)
	}
	changed := f.use
	changed.KnowledgeScope = "global"
	_, err = f.db.RecordApplication(changed)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	r := f.use
	r.Key, r.PreviousEventID, r.State = "late-local-decision", &seen.ID, "applied"
	if _, err := f.db.RecordApplication(r); err != nil {
		t.Fatal(err)
	}
	read, err := f.db.ReadApplication(protocol.ApplicationReadRequest{Scope: r.Scope, ApplicationID: r.ApplicationID})
	if err != nil || len(read.Events) != 2 {
		t.Fatalf("history after upgrade: %+v %v", read, err)
	}
	for _, event := range read.Events {
		if event.KnowledgeScope != "" || event.KnowledgeID != f.use.KnowledgeID {
			t.Fatalf("legacy event changed owner: %+v", event)
		}
	}
}

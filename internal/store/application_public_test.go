package store

import (
	"encoding/json"
	"path/filepath"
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
	path := filepath.Join(t.TempDir(), "v16.lbug")
	db := openLearningSpikeDB(t, path)
	for _, migration := range migrations[:16] {
		for _, stmt := range migration {
			spikeQuery(t, db, stmt, nil)
		}
	}
	spikeQuery(t, db, "MATCH(s:BigBrainSchema) SET s.version='16';", nil)
	const scope = "project:A"
	eventID := "v16-event"
	const historicalRequest = `{"application_id":"saved-use","attempt_id":"v16-attempt","context_fingerprint":"v16-facts","deviation":null,"experience_id":"v16-episode","key":"historical-use","knowledge_id":"v16-family","knowledge_revision":1,"previous_event_id":null,"recorded_at":"2026-11-30T12:00:00Z","scope":"project:A","state":"seen","transition_reason":"The operator saw the check."}`
	var use protocol.ApplicationRecordRequest
	if err := json.Unmarshal([]byte(historicalRequest), &use); err != nil {
		t.Fatal(err)
	}
	var historicalEvent map[string]any
	if err := json.Unmarshal([]byte(historicalRequest), &historicalEvent); err != nil {
		t.Fatal(err)
	}
	delete(historicalEvent, "key")
	historicalEvent["id"], historicalEvent["kind"], historicalEvent["contract_version"] = eventID, "application", 1
	payload, err := protocol.CanonicalLearningJSON(historicalEvent)
	if err != nil {
		t.Fatal(err)
	}
	source := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "original", Text: "Observed check", Source: "Trial"})
	putAdviceFixture(t, db, scope, use.KnowledgeID, "Inspect the installed application", protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, source.ID)
	// Install the actual pre-v17 representation and its historical canonical
	// receipt, independent of later declaration columns or write methods.
	spikeQuery(t, db, `CREATE (:Memory{scope:$scope,id:$episode,status:'active'}),
(:LearningExperience{scope:$scope,id:$episode}),(:LearningAttempt{scope:$scope,id:$attempt,experience_id:$episode}),
(:LearningApplication {id:$pk,scope:$scope,application_id:$app,experience_id:$episode,attempt_id:$attempt,knowledge_id:$family,knowledge_revision:1,current_event_id:$event}),
(:LearningApplicationEvent{id:$event,scope:$scope,application_id:$app,state:'seen',payload:$payload,recorded_at:$at}),
(:Receipt{key:$key,operation:'application-record-v1',scope:$scope,result_id:$event,deleted:false,fingerprint:'d565063bfa6a261294a6f1e9d5d03b655791d7a1bc5ce06d67026923e47ad720'});`,
		map[string]any{"scope": scope, "episode": use.ExperienceID, "attempt": use.AttemptID, "pk": applicationKey(scope, use.ApplicationID), "app": use.ApplicationID, "family": use.KnowledgeID, "event": eventID, "payload": string(payload), "at": use.RecordedAt, "key": use.Key})
	requireSpikeRows(t, db, `MATCH(r:Receipt{key:$key}) RETURN r.operation;`, map[string]any{"key": use.Key}, []any{"application-record-v1"})
	before := spikeQuery(t, db, `MATCH(e:LearningApplicationEvent{id:$id}) RETURN e.payload;`, map[string]any{"id": eventID})[0][0].(string)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(before), &fields); err != nil {
		t.Fatal(err)
	}
	if _, added := fields["knowledge_scope"]; added {
		t.Fatal("new field emitted in historical local event")
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	requireSpikeRows(t, db, `MATCH(a:LearningApplication{application_id:$id}) RETURN a.knowledge_scope;`, map[string]any{"id": use.ApplicationID}, []any{nil})
	requireSpikeRows(t, db, `MATCH(e:LearningApplicationEvent{id:$id}) RETURN e.payload;`, map[string]any{"id": eventID}, []any{before})
	seenAgain, err := db.RecordApplication(use)
	if err != nil || !seenAgain.Replayed || seenAgain.ID != eventID {
		t.Fatalf("migrated replay: %+v %v", seenAgain, err)
	}
	changed := use
	changed.KnowledgeScope = "global"
	_, err = db.RecordApplication(changed)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	r := use
	r.Key, r.PreviousEventID, r.State = "late-local-decision", &eventID, "applied"
	if _, err := db.RecordApplication(r); err != nil {
		t.Fatal(err)
	}
	read, err := db.ReadApplication(protocol.ApplicationReadRequest{Scope: r.Scope, ApplicationID: r.ApplicationID})
	if err != nil || len(read.Events) != 2 {
		t.Fatalf("history after upgrade: %+v %v", read, err)
	}
	for _, event := range read.Events {
		if event.KnowledgeScope != "" || event.KnowledgeID != use.KnowledgeID {
			t.Fatalf("legacy event changed owner: %+v", event)
		}
	}
}

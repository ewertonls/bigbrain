package store

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func preferenceRequest(scope, user, key string) protocol.PreferenceDeclareRequest {
	return protocol.PreferenceDeclareRequest{Scope: scope, UserID: user, Key: key, Topic: "language", Value: "Go", Source: "User request in the editor", Origin: "explicit_user", ExcludedWhen: []protocol.Condition{}}
}

func TestPreferenceScopedRevisionsReplayAndErasure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	first := preferenceRequest("project:A", "sam", "declare")
	w, err := db.DeclarePreference(first)
	if err != nil {
		t.Fatal(err)
	}
	correction := first
	correction.Key, correction.PreferenceID, correction.ExpectedRevision, correction.Value = "correct", w.ID, 1, "Rust"
	correction.Source = "New explicit instruction"
	correction.AppliesWhen = &protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	correction.ExcludedWhen = []protocol.Condition{{Field: "target.os", Op: "eq", Value: "windows"}}
	v, err := db.DeclarePreference(correction)
	if err != nil || v.ID == w.ID {
		t.Fatalf("correction: %+v %v", v, err)
	}
	conflict := correction
	conflict.Key = "stale"
	_, err = db.DeclarePreference(conflict)
	requireCode(t, err, "STALE_REVISION")
	other := preferenceRequest("global", "sam", "global-default")
	global, err := db.DeclarePreference(other)
	if err != nil {
		t.Fatal(err)
	}
	wrong := protocol.PreferenceReadRequest{Scope: "project:B", UserID: first.UserID, PreferenceID: v.ID}
	_, err = db.ReadPreference(wrong)
	requireCode(t, err, "NOT_FOUND")
	wrong.Scope, wrong.UserID = first.Scope, "sally"
	_, err = db.ReadPreference(wrong)
	requireCode(t, err, "NOT_FOUND")
	otherUser := preferenceRequest(first.Scope, "sally", "other-user")
	if _, err := db.DeclarePreference(otherUser); err != nil {
		t.Fatal(err)
	}
	hidden := correction
	hidden.Key, hidden.UserID = "hidden", "sally"
	_, err = db.DeclarePreference(hidden)
	requireCode(t, err, "NOT_FOUND")

	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	for _, step := range []struct {
		req protocol.PreferenceDeclareRequest
		id  string
	}{{first, w.ID}, {correction, v.ID}} {
		x, err := db.DeclarePreference(step.req)
		if err != nil || !x.Replayed || x.ID != step.id {
			t.Fatalf("replay %q: %+v %v", step.req.Key, x, err)
		}
	}
	for _, step := range []struct {
		id      string
		ordinal *int64
		value   string
		want    int64
	}{{w.ID, nil, "Rust", 2}, {w.ID, new(int64(1)), "Go", 1}, {v.ID, nil, "Rust", 2}} {
		got, err := db.ReadPreference(protocol.PreferenceReadRequest{Scope: first.Scope, UserID: first.UserID, PreferenceID: step.id, Revision: step.ordinal})
		if err != nil || got.ID != w.ID || got.Revision != step.want || got.Value != step.value {
			t.Fatalf("history %q: %+v %v", step.id, got, err)
		}
		if got.Revision == 2 && (got.Source != correction.Source || !reflect.DeepEqual(got.AppliesWhen, correction.AppliesWhen) || !reflect.DeepEqual(got.ExcludedWhen, correction.ExcludedWhen)) {
			t.Fatalf("lost conditions: %+v", got)
		}
	}
	_, err = db.ReadPreference(protocol.PreferenceReadRequest{Scope: first.Scope, UserID: first.UserID, PreferenceID: v.ID, Revision: new(int64(1))})
	requireCode(t, err, "NOT_FOUND")
	changed := correction
	changed.Value = "Changed same key"
	_, err = db.DeclarePreference(changed)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")

	remove := protocol.PreferenceDeleteRequest{Scope: first.Scope, UserID: first.UserID, PreferenceID: w.ID, ExpectedRevision: 1, Key: "erase"}
	_, err = db.DeletePreference(remove)
	requireCode(t, err, "STALE_REVISION")
	remove.ExpectedRevision = 2
	db.BeforeCommit = func() { panic("interrupt deletion") }
	func() {
		defer func() {
			if recover() != "interrupt deletion" {
				t.Fatal("missed deletion boundary")
			}
		}()
		_, _ = db.DeletePreference(remove)
	}()
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	p, err := db.preferenceFor(first.Scope, first.UserID, first.Topic)
	if err != nil || p == nil || p.ID != w.ID || p.Revision != 2 {
		t.Fatalf("interrupted erase: %+v %v", p, err)
	}
	if _, err := db.DeletePreference(remove); err != nil {
		t.Fatal(err)
	}
	params := map[string]any{"family": w.ID}
	for _, query := range []string{"MATCH(h:PreferenceHead{preference_id:$family}) RETURN count(*);", "MATCH(v:PreferenceRevision{preference_id:$family}) RETURN count(*);"} {
		requireSpikeRows(t, db, query, params, []any{int64(0)})
	}
	for _, key := range []string{first.Key, correction.Key} {
		requireSpikeRows(t, db, `MATCH(r:Receipt{key:$key}) RETURN r.deleted,r.result_id,r.scope,r.operation;`, map[string]any{"key": key}, []any{true, nil, nil, nil})
	}
	newFamily := first
	newFamily.Key = "start-again"
	recreated, err := db.DeclarePreference(newFamily)
	if err != nil || recreated.ID == w.ID {
		t.Fatalf("recreate: %+v %v", recreated, err)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	for _, old := range []protocol.PreferenceDeclareRequest{first, correction} {
		_, err := db.DeclarePreference(old)
		requireCode(t, err, "RESOURCE_DELETED")
	}
	_, err = db.DeclarePreference(changed)
	requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	late := correction
	late.Key = "late-follow-up"
	_, err = db.DeclarePreference(late)
	requireCode(t, err, "NOT_FOUND")
	if replay, err := db.DeletePreference(remove); err != nil || !replay.Replayed || replay.ID != w.ID {
		t.Fatalf("late delete replay: %+v %v", replay, err)
	}
	for scope, want := range map[string]string{first.Scope: recreated.ID, "global": global.ID} {
		current, err := db.preferenceFor(scope, first.UserID, first.Topic)
		if err != nil || current == nil || current.ID != want {
			t.Fatalf("current for %s: %+v %v", scope, current, err)
		}
	}
}

func TestPreferenceMigrationLeavesProseUnqualified(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v17.lbug")
	db := openLearningSpikeDB(t, path)
	for _, migration := range migrations[:17] {
		for _, statement := range migration {
			spikeQuery(t, db, statement, nil)
		}
	}
	spikeQuery(t, db, "MATCH(s:BigBrainSchema) SET s.version='17';", nil)
	r := protocol.RecordRequest{Scope: "project:A", Key: "legacy", Type: "preference", Text: "Sam prefers Go", Source: "Old note"}
	legacy := recordForTest(t, db, r)
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	p, err := db.preferenceFor(r.Scope, "sam", "language")
	if err != nil || p != nil {
		t.Fatalf("legacy default: %+v %v", p, err)
	}
	if replay, err := db.Record(r); err != nil || !replay.Replayed || replay.ID != legacy.ID {
		t.Fatalf("legacy receipt: %+v %v", replay, err)
	}
	w, err := db.DeclarePreference(preferenceRequest(r.Scope, "sam", "explicit"))
	if err != nil {
		t.Fatal(err)
	}
	found := queryForTest(t, db, protocol.QueryRequest{Scope: r.Scope, ID: w.ID})
	if len(found.Matches) != 0 {
		t.Fatalf("explicit preference entered generic retrieval: %+v", found)
	}
}

func TestPreferenceSelectorDistinguishesMissingAndDamaged(t *testing.T) {
	for _, tc := range []struct{ name, mutation string }{
		{"missing payload", `MATCH(v:PreferenceRevision{preference_id:$family,revision:2}) SET v.payload='{}';`},
		{"mismatched binding", `MATCH(h:PreferenceHead{preference_id:$family}) SET h.scope='project:B';`},
		{"orphaned revisions", `MATCH(h:PreferenceHead{preference_id:$family}) DELETE h;`},
		{"head behind its correction", `MATCH(h:PreferenceHead{preference_id:$family}) SET h.revision=1;`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "broken.lbug"), raceSafeMaxDBSize)
			r := preferenceRequest("project:A", "sam", "explicit")
			first, err := db.DeclarePreference(r)
			if err != nil {
				t.Fatal(err)
			}
			r.PreferenceID, r.ExpectedRevision, r.Key, r.Value = first.ID, 1, "new-default", "Rust"
			if _, err := db.DeclarePreference(r); err != nil {
				t.Fatal(err)
			}
			spikeQuery(t, db, tc.mutation, map[string]any{"family": first.ID})
			p, err := db.preferenceFor(r.Scope, r.UserID, r.Topic)
			if !errors.Is(err, errInvalidStoredPreference) || p != nil {
				t.Fatalf("imported head: %+v %v", p, err)
			}
			unknown, err := db.preferenceFor(r.Scope, "nobody", r.Topic)
			if err != nil || unknown != nil {
				t.Fatalf("absent head: %+v %v", unknown, err)
			}
		})
	}
}

func TestPreferenceGapRefusesReadCorrectionAndErasure(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "incomplete.lbug"), raceSafeMaxDBSize)
	create := preferenceRequest("project:A", "sam", "create")
	first, err := db.DeclarePreference(create)
	if err != nil {
		t.Fatal(err)
	}
	second := create
	second.Key, second.PreferenceID, second.ExpectedRevision, second.Value = "second", first.ID, 1, "Rust"
	middle, err := db.DeclarePreference(second)
	if err != nil {
		t.Fatal(err)
	}
	third := second
	third.Key, third.ExpectedRevision, third.Value = "third", 2, "Zig"
	if _, err := db.DeclarePreference(third); err != nil {
		t.Fatal(err)
	}
	spikeQuery(t, db, "MATCH(v:PreferenceRevision {id:$id}) DELETE v;", map[string]any{"id": middle.ID})

	read := protocol.PreferenceReadRequest{Scope: create.Scope, UserID: create.UserID, PreferenceID: first.ID}
	if _, err := db.ReadPreference(read); !errors.Is(err, errInvalidStoredPreference) {
		t.Fatalf("read incomplete history: %v", err)
	}
	if _, err := db.preferenceFor(create.Scope, create.UserID, create.Topic); !errors.Is(err, errInvalidStoredPreference) {
		t.Fatalf("selected incomplete history: %v", err)
	}
	next := third
	next.Key, next.ExpectedRevision = "next", 3
	if _, err := db.DeclarePreference(next); !errors.Is(err, errInvalidStoredPreference) {
		t.Fatalf("advanced incomplete history: %v", err)
	}
	remove := protocol.PreferenceDeleteRequest{Scope: create.Scope, UserID: create.UserID, Key: "erase", PreferenceID: first.ID, ExpectedRevision: 3}
	if _, err := db.DeletePreference(remove); !errors.Is(err, errInvalidStoredPreference) {
		t.Fatalf("erased with unreachable receipt: %v", err)
	}
	for _, body := range []protocol.PreferenceDeclareRequest{create, second, third} {
		if replay, err := db.DeclarePreference(body); err != nil || !replay.Replayed {
			t.Fatalf("partially tombstoned %q: %+v %v", body.Key, replay, err)
		}
	}
	// The recovered identity is sufficient for complete physical erasure even
	// when the old text was damaged and can no longer be interpreted.
	spikeQuery(t, db, `CREATE (:PreferenceRevision{id:$id,scope:$scope,user_id:$user,topic:$topic,preference_id:$family,revision:2,payload:'damaged'});`,
		map[string]any{"id": middle.ID, "scope": second.Scope, "user": second.UserID, "topic": second.Topic, "family": first.ID})
	if _, err := db.DeletePreference(remove); err != nil {
		t.Fatal(err)
	}
	for _, body := range []protocol.PreferenceDeclareRequest{create, second, third} {
		_, err := db.DeclarePreference(body)
		requireCode(t, err, "RESOURCE_DELETED")
	}
}

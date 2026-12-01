package store

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	lbug "github.com/LadybugDB/go-ladybug"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

// These tables belong to the disposable BB-0067 experiment. The production
// schema marker stays at v8 throughout the experiment, including on reopen.
func installLearningSpikeTables(t *testing.T, db *Store) {
	t.Helper()
	for _, sql := range []string{
		"BEGIN TRANSACTION;",
		"CREATE NODE TABLE LearningHead(knowledge_id STRING, scope STRING, revision INT64, PRIMARY KEY(knowledge_id));",
		"CREATE NODE TABLE LearningRevision(id STRING, knowledge_id STRING, scope STRING, revision INT64, lifecycle STRING, payload STRING, required_support INT64, PRIMARY KEY(id));",
		"CREATE REL TABLE LearningSupport(FROM LearningRevision TO Memory, scope STRING);",
		"COMMIT;",
	} {
		spikeQuery(t, db, sql, nil)
	}
}

func spikeQuery(t *testing.T, db *Store, sql string, args map[string]any) [][]any {
	t.Helper()
	rows, err := db.query(sql, args)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func requireSpikeRows(t *testing.T, db *Store, sql string, args map[string]any, want ...[]any) {
	t.Helper()
	if got := spikeQuery(t, db, sql, args); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s returned %v, want %v", sql, got, want)
	}
}

// Bypass automatic opening-time migrations so this historical fixture remains
// reproducible when a later task registers the production migration.
func openLearningSpikeDB(t *testing.T, path string) *Store {
	t.Helper()
	config := lbug.DefaultSystemConfig()
	config.MaxNumThreads = 2
	config.MaxDbSize = raceSafeMaxDBSize
	native, err := lbug.OpenDatabase(path, config)
	if err != nil {
		if native != nil {
			native.Close()
		}
		t.Fatal(err)
	}
	conn, err := lbug.OpenConnection(native)
	if err != nil {
		if conn != nil {
			conn.Close()
		}
		native.Close()
		t.Fatal(err)
	}
	db := &Store{database: native, connection: conn, indexes: make(map[string]*scopeIndex), cachePath: path + ".vectors"}
	t.Cleanup(db.Close)
	return db
}

func createLearningSpikeV8(t *testing.T, db *Store) {
	t.Helper()
	spikeQuery(t, db, "BEGIN TRANSACTION;", nil)
	for _, migration := range migrations[:8] {
		for _, sql := range migration {
			spikeQuery(t, db, sql, nil)
		}
	}
	spikeQuery(t, db, "MATCH (s:BigBrainSchema {name:'foundation'}) SET s.version='8';", nil)
	spikeQuery(t, db, "COMMIT;", nil)
}

// Inputs here have already been decoded into their operation's types. Round
// trip through JSON objects for recursive key ordering, preserving int64s.
func canonicalSpikeJSON(value any) (json.RawMessage, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	b, err = json.Marshal(obj)
	if len(b) > 64<<10 {
		return nil, protocol.NewError("INVALID_REQUEST", "Canonical learning object exceeds 65536 bytes.")
	}
	return b, err
}

func TestLearningContractSpikeCanonicalBytes(t *testing.T) {
	// Include a multibyte rune, an escaped ampersand and an int64 that cannot
	// round trip exactly through a JSON decoder's default float64.
	obj := map[string]any{"text": "é&", "revision": int64(1<<53 + 1)}
	const prefix = `{"revision":9007199254740993,"text":"é\u0026"}`
	b, err := canonicalSpikeJSON(obj)
	if err != nil || string(b) != prefix {
		t.Fatalf("canonical bytes: %s, %v", b, err)
	}
	exact := "é&" + strings.Repeat("a", (64<<10)-len(prefix))
	obj["text"] = exact
	if b, err := canonicalSpikeJSON(obj); err != nil || len(b) != 64<<10 {
		t.Fatalf("exact fit: %d bytes, %v", len(b), err)
	}
	obj["text"] = exact + "a"
	_, err = canonicalSpikeJSON(obj)
	requireCode(t, err, "INVALID_REQUEST")
}

// This test projects only the fields needed for CAS, storage and replay. Its
// rows stay candidates. The scope spike separately tests the domain gate that
// would permit an actual knowledge-qualify-v1 operation to mark one qualified.
type spikeRevisionRequest struct {
	Scope            string          `json:"scope"`
	Key              string          `json:"key"`
	KnowledgeID      string          `json:"knowledge_id,omitempty"`
	ExpectedRevision int64           `json:"expected_revision"`
	Payload          json.RawMessage `json:"payload"`
}

func (r spikeRevisionRequest) save(db *Store) (protocol.WriteResult, error) {
	operation := "knowledge-revise-v1"
	if r.KnowledgeID == "" {
		operation = "knowledge-qualify-v1"
	}
	payload, err := canonicalSpikeJSON(r.Payload)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := canonicalSpikeJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return db.write(operation, r.Scope, r.Key, "", body, func(id string) error {
		family := r.KnowledgeID
		if family == "" {
			family = id
			_, err := db.query(`CREATE (:LearningHead {knowledge_id:$id, scope:$scope, revision:1});`, map[string]any{"id": id, "scope": r.Scope})
			if err != nil {
				return err
			}
		} else {
			rows, err := db.query(`MATCH (h:LearningHead {knowledge_id:$family, scope:$scope})
WHERE h.revision=$expected SET h.revision=$next RETURN h.revision;`, map[string]any{"family": family, "scope": r.Scope, "expected": r.ExpectedRevision, "next": r.ExpectedRevision + 1})
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				visible, err := db.query("MATCH (h:LearningHead {knowledge_id:$id, scope:$scope}) RETURN h.revision;", map[string]any{"id": family, "scope": r.Scope})
				if err != nil {
					return err
				}
				if len(visible) == 0 {
					return protocol.NewError("NOT_FOUND", "Knowledge not found in the selected scope.")
				}
				return protocol.NewError("STALE_REVISION", "The expected head did not advance.")
			}
		}
		_, err := db.query(`CREATE (:LearningRevision {id:$id, knowledge_id:$family, scope:$scope,
revision:$next, lifecycle:'candidate', payload:$payload, required_support:0});`, map[string]any{
			"id": id, "family": family, "scope": r.Scope, "next": r.ExpectedRevision + 1, "payload": string(payload),
		})
		return err
	})
}

// A published revision is global, but its receipt belongs to the origin.
// Authorize by the owned family and match creator receipts by result ID.
func deleteSpikeKnowledge(db *Store, r protocol.MemoryWriteRequest) (protocol.WriteResult, error) {
	body, err := canonicalSpikeJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return db.write("knowledge-delete-v1", r.Scope, r.Key, r.ID, body, func(id string) error {
		args := map[string]any{"id": id, "scope": r.Scope}
		rows, err := db.query(`MATCH (v:LearningRevision {knowledge_id:$id, scope:$scope}), (r:Receipt)
WHERE r.result_id=v.id AND r.operation IN ['knowledge-qualify-v1','knowledge-revise-v1','knowledge-publish-v1']
RETURN r.key, r.operation, r.scope, r.fingerprint;`, args)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return protocol.NewError("NOT_FOUND", "Knowledge not found in the selected scope.")
		}
		for _, row := range rows {
			hash := removedFingerprint(row[1].(string), row[2].(string), row[3].(string))
			_, err := db.query(`MATCH (r:Receipt {key:$key}) SET r.deleted=true, r.fingerprint=$hash,
r.scope=NULL, r.operation=NULL, r.result_id=NULL;`, map[string]any{"key": row[0], "hash": hash})
			if err != nil {
				return err
			}
		}
		if _, err := db.query(`MATCH (v:LearningRevision {knowledge_id:$id, scope:$scope}) DETACH DELETE v;`, args); err != nil {
			return err
		}
		_, err = db.query(`MATCH (h:LearningHead {knowledge_id:$id, scope:$scope}) DELETE h;`, args)
		return err
	})
}

func TestLearningContractSpikeStorage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v8.lbug")
	db := openLearningSpikeDB(t, path)
	createLearningSpikeV8(t, db)
	spikeQuery(t, db, "BEGIN TRANSACTION;", nil)
	spikeQuery(t, db, "CREATE (:Memory {id:'D1', scope:'project:A', text:'Orbit', source:'Decision 12', recorded_at:'then', status:'active'});", nil)
	// Freeze the known v1 bytes, independently of the request struct that will
	// be used on replay. Regenerating this hash in the test would mask drift.
	spikeQuery(t, db, `CREATE (:Receipt {key:'saved', operation:'record', scope:'project:A', result_id:'D1',
fingerprint:'2d0eb1f86e6e5ba3486715a2ef100c35086a7454e4463d8e709e1689b9e16a5e', deleted:false});`, nil)
	spikeQuery(t, db, "COMMIT;", nil)
	old := protocol.RecordRequest{Key: "saved", Scope: "project:A", Text: "Orbit", Source: "Decision 12"}
	oldReplay := func() {
		t.Helper()
		if got := recordForTest(t, db, old); got != (protocol.WriteResult{ID: "D1", Replayed: true}) {
			t.Fatalf("saved v8 record replay = %+v", got)
		}
	}
	reopen := func() {
		t.Helper()
		db.Close()
		db = openLearningSpikeDB(t, path)
		requireSpikeRows(t, db, "MATCH (s:BigBrainSchema {name:'foundation'}) RETURN s.version;", nil, []any{"8"})
		oldReplay()
	}
	reopen()
	installLearningSpikeTables(t, db)
	create := spikeRevisionRequest{Scope: "project:A", Key: "first", Payload: json.RawMessage(`{"ordinal":1,"statement":"Check cópia"}`)}

	// Interrupt after both the head/revision and Receipt have been staged. The
	// normal Store.write defer must roll back all three before we retry the key.
	const interrupted = "simulated interruption before commit"
	func() {
		db.BeforeCommit = func() { panic(interrupted) }
		defer func() {
			db.BeforeCommit = nil
			if got := recover(); got != interrupted {
				t.Fatalf("pre-commit interruption = %v", got)
			}
		}()
		_, err := create.save(db)
		t.Fatalf("failed to reach the pre-commit hook: %v", err)
	}()
	reopen()
	requireSpikeRows(t, db, "MATCH (r:Receipt {key:'first'}) RETURN r.key;", nil)
	requireSpikeRows(t, db, "MATCH (h:LearningHead) RETURN h.knowledge_id;", nil)
	requireSpikeRows(t, db, "MATCH (v:LearningRevision) RETURN v.id;", nil)
	created, err := create.save(db)
	if err != nil || created.Replayed || created.ID == "" {
		t.Fatalf("first commit = %+v, %v", created, err)
	}
	reopen()
	checkReplay := func(request spikeRevisionRequest, id string) {
		t.Helper()
		got, err := request.save(db)
		if err != nil || got != (protocol.WriteResult{ID: id, Replayed: true}) {
			t.Fatalf("replay of %s = %+v, %v", request.Key, got, err)
		}
	}
	checkReplay(create, created.ID)
	reordered := create
	reordered.Payload = json.RawMessage(`{ "statement": "Check cópia", "ordinal": 1 }`)
	checkReplay(reordered, created.ID)

	// Two independently submitted writes contend for the same head through the
	// single serialized write owner, as in daemon.operation's databaseMu.
	var owner sync.Mutex
	start := make(chan struct{})
	type outcome struct {
		request spikeRevisionRequest
		result  protocol.WriteResult
		err     error
	}
	done := make(chan outcome, 2)
	for _, key := range []string{"writer-a", "writer-b"} {
		request := spikeRevisionRequest{Scope: create.Scope, Key: key, KnowledgeID: created.ID, ExpectedRevision: 1,
			Payload: json.RawMessage(`{"statement":"` + key + `"}`)}
		go func() {
			<-start
			owner.Lock()
			result, err := request.save(db)
			owner.Unlock()
			done <- outcome{request, result, err}
		}()
	}
	close(start)
	winner, loser := <-done, <-done
	if winner.err != nil {
		winner, loser = loser, winner
	}
	if winner.err != nil || winner.result.Replayed || winner.result.ID == "" || winner.result.ID == created.ID {
		t.Fatalf("winning advance = %+v", winner)
	}
	requireCode(t, loser.err, "STALE_REVISION")
	reopen()
	checkReplay(winner.request, winner.result.ID)
	requireSpikeRows(t, db, "MATCH (r:Receipt {key:$key}) RETURN r.key;", map[string]any{"key": loser.request.Key})
	requireSpikeRows(t, db, "MATCH (h:LearningHead) RETURN h.knowledge_id, h.scope, h.revision;", nil, []any{created.ID, create.Scope, int64(2)})
	requireSpikeRows(t, db, "MATCH (v:LearningRevision) RETURN v.id, v.knowledge_id, v.revision, v.payload ORDER BY v.revision;", nil,
		[]any{created.ID, created.ID, int64(1), string(create.Payload)}, []any{winner.result.ID, created.ID, int64(2), string(winner.request.Payload)})

	remove := protocol.MemoryWriteRequest{Key: "remove", Scope: create.Scope, ID: created.ID}
	if got, err := deleteSpikeKnowledge(db, remove); err != nil || got != (protocol.WriteResult{ID: created.ID}) {
		t.Fatalf("delete = %+v, %v", got, err)
	}
	reopen()
	if got, err := deleteSpikeKnowledge(db, remove); err != nil || got != (protocol.WriteResult{ID: created.ID, Replayed: true}) {
		t.Fatalf("delete replay = %+v, %v", got, err)
	}
	for _, request := range []spikeRevisionRequest{create, winner.request} {
		_, err := request.save(db)
		requireCode(t, err, "RESOURCE_DELETED")
		request.Payload = json.RawMessage(`{"statement":"different"}`)
		_, err = request.save(db)
		requireCode(t, err, "IDEMPOTENCY_CONFLICT")
	}
	requireSpikeRows(t, db, "MATCH (r:Receipt {deleted:true}) RETURN r.operation, r.scope, r.result_id;", nil,
		[]any{nil, nil, nil}, []any{nil, nil, nil})
	requireSpikeRows(t, db, "MATCH (h:LearningHead) RETURN h.knowledge_id;", nil)
	requireSpikeRows(t, db, "MATCH (v:LearningRevision) RETURN v.id;", nil)
}

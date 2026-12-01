package store

import (
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// The v8 catalog is the production sequence at 7bac8cc with go-ladybug
// v0.17.0. Fixed fingerprints below come from the deployed record encoding.
func TestLearningMigrationV8ReplayAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v8.lbug")
	db := openLearningSpikeDB(t, path)
	createLearningSpikeV8(t, db)
	const scope = "project:A"
	spikeQuery(t, db, `CREATE (:Memory {id:'D1', scope:'project:A', text:'Orbit', source:'Decision 12', recorded_at:'then', memory_type:'unknown', status:'active'});`, nil)
	spikeQuery(t, db, `CREATE (:Receipt {key:'saved', operation:'record', scope:'project:A', result_id:'D1', fingerprint:'2d0eb1f86e6e5ba3486715a2ef100c35086a7454e4463d8e709e1689b9e16a5e', deleted:false});`, nil)
	spikeQuery(t, db, `CREATE (:Receipt {key:'removed', fingerprint:'2fef3fac99e0ac2d31b1f8c4370c75cce99acf05793790ea5090afae537e5cfe', deleted:true});`, nil)
	original := recordForTest(t, db, protocol.RecordRequest{Scope: scope, Key: "observation", Type: "observation", Text: "The clean install failed.", Source: "Package check"})
	proposal := protocol.ConsolidateRequest{Scope: scope, Key: "extract", EvidenceIDs: []string{original.ID}}
	extract := consolidateForTest(t, db, proposal)
	proposal.Key = "external"
	proposal.ExternalProposal = &protocol.ExternalProposal{Text: "Exercise the relocated package.", AppliesWhen: "Dynamic library", Rationale: "Clean install failed", Producer: "Fixture agent"}
	external := consolidateForTest(t, db, proposal)
	public := protocol.PublishRequest{Scope: scope, Key: "publish", ProposalID: external.ID, Approve: true, Text: "Verify a relocated installation.", Source: "Release review"}
	lesson, err := db.Publish(public)
	if err != nil {
		t.Fatal(err)
	}
	publicNote := recordForTest(t, db, protocol.RecordRequest{Scope: "global", Key: "note", Type: "observation", Text: "Install layout", Source: "Release guide"})
	edge := linkForTest(t, db, protocol.LinkRequest{Scope: "global", Key: "cites", FromID: lesson.ID, ToID: publicNote.ID, Kind: "cites", Weight: 1, Source: "Release guide"})
	use := protocol.FeedbackRequest{FeedbackTarget: protocol.FeedbackTarget{Scope: scope, Key: "used", RelationshipID: edge.ID, Author: "Operator", Source: "Review", IncludeGlobal: true}, EvidenceID: original.ID}
	if _, err := db.Feedback(use); err != nil {
		t.Fatal(err)
	}
	dispute, err := db.Reconcile(protocol.ReconcileRequest{Scope: scope, Key: "dispute", IncludeGlobal: true, SupportingID: lesson.ID, ContraryID: original.ID, Outcome: "disputed", Text: "Confirm on target.", AppliesWhen: "Clean install", Rationale: "Tool reports failure", Author: "Reviewer", Source: "Review"})
	if err != nil {
		t.Fatal(err)
	}

	// Save v8 results through the read APIs. The comparison includes IDs, source
	// text, legacy proposal provenance, graph direction and private adjustments.
	historyIDs := []string{"D1", original.ID, extract.ID, external.ID, lesson.ID, dispute.ID}
	history := func() []protocol.HistoryResult {
		t.Helper()
		var snapshots []protocol.HistoryResult
		for _, id := range historyIDs {
			h, err := db.History(protocol.HistoryRequest{Scope: scope, ID: id, IncludeGlobal: true})
			if err != nil {
				t.Fatal(err)
			}
			snapshots = append(snapshots, h)
		}
		return snapshots
	}
	q := protocol.QueryRequest{Scope: "project:B", IncludeGlobal: true, Mode: "text", Text: "relocated"}
	wantHistory := history()
	wantQuery := queryForTest(t, db, q)
	if len(wantQuery.Matches) != 1 || wantQuery.Matches[0].ID != lesson.ID {
		t.Fatalf("v8 search: %+v", wantQuery)
	}
	feedback := protocol.FeedbackHistoryRequest{Scope: scope, RelationshipID: edge.ID, IncludeGlobal: true}
	wantEvents, err := db.FeedbackHistory(feedback)
	if err != nil || len(wantEvents.Events) != 1 {
		t.Fatalf("v8 feedback: %+v, %v", wantEvents, err)
	}
	for range 2 {
		db.Close()
		db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
		requireSpikeRows(t, db, "MATCH (s:BigBrainSchema) RETURN s.version;", nil, []any{strconv.Itoa(len(migrations))})
		old := protocol.RecordRequest{Scope: scope, Key: "saved", Text: "Orbit", Source: "Decision 12"}
		if got := recordForTest(t, db, old); got != (protocol.WriteResult{ID: "D1", Replayed: true}) {
			t.Fatalf("v8 receipt: %+v", got)
		}
		old.Key = "removed"
		_, err := db.Record(old)
		requireCode(t, err, "RESOURCE_DELETED")
		old.Text = "different"
		_, err = db.Record(old)
		requireCode(t, err, "IDEMPOTENCY_CONFLICT")
		if got, err := db.Publish(public); err != nil || got != (protocol.WriteResult{ID: lesson.ID, Replayed: true}) {
			t.Fatalf("publication replay: %+v, %v", got, err)
		}
		if got := history(); !reflect.DeepEqual(got, wantHistory) {
			t.Fatalf("history changed after v8 migration: %+v", got)
		}
		if got := queryForTest(t, db, q); !reflect.DeepEqual(got, wantQuery) {
			t.Fatalf("search changed after v8 migration: %+v", got)
		}
		if got, err := db.FeedbackHistory(feedback); err != nil || !reflect.DeepEqual(got, wantEvents) {
			t.Fatalf("feedback changed: %+v, %v", got, err)
		}
		requireSpikeRows(t, db, "MATCH (m:Memory) WHERE m.evidence_origin IS NOT NULL OR m.evidence_group_id IS NOT NULL OR m.observed_at IS NOT NULL OR m.check_receipt IS NOT NULL RETURN m.id;", nil)
		for _, table := range []string{"LearningOutcome", "LearningApplication", "LearningHead", "LearningRevision"} {
			requireSpikeRows(t, db, "MATCH (n:"+table+") RETURN count(n);", nil, []any{int64(0)})
		}
	}
}

func TestLearningMigrationRollsBackAndRejectsFutureSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "damaged.lbug")
	db := openLearningSpikeDB(t, path)
	createLearningSpikeV8(t, db)
	// A table-name collision late in v9 must roll back even earlier ALTERs.
	spikeQuery(t, db, "CREATE NODE TABLE LearningHead(old_id STRING, PRIMARY KEY(old_id));", nil)
	tables := func() [][]any { return spikeQuery(t, db, "CALL SHOW_TABLES() RETURN name ORDER BY name;", nil) }
	columns := func() [][]any { return spikeQuery(t, db, "CALL TABLE_INFO('Memory') RETURN name ORDER BY name;", nil) }
	wantTables, wantColumns := tables(), columns()
	requireCode(t, db.openSchema(), "DATABASE_INCOMPATIBLE")
	db.Close()
	db = openLearningSpikeDB(t, path)
	requireSpikeRows(t, db, "MATCH (s:BigBrainSchema) RETURN s.version;", nil, []any{"8"})
	if !reflect.DeepEqual(tables(), wantTables) || !reflect.DeepEqual(columns(), wantColumns) {
		t.Fatal("failed migration changed the v8 catalog")
	}
	requireSpikeRows(t, db, "MATCH (h:LearningHead) RETURN h.old_id;", nil)
	spikeQuery(t, db, "DROP TABLE LearningHead;", nil)
	if err := db.openSchema(); err != nil {
		t.Fatal(err)
	}

	// A newer database keeps its schema, marker and content on a rejected open.
	spikeQuery(t, db, "MATCH (s:BigBrainSchema) SET s.version='999';", nil)
	spikeQuery(t, db, "CREATE (:LearningHead {knowledge_id:'future',scope:'project:A',revision:5});", nil)
	wantTables, wantColumns = tables(), columns()
	db.Close()
	db = openLearningSpikeDB(t, path)
	requireCode(t, db.openSchema(), "DATABASE_INCOMPATIBLE")
	db.Close()
	db = openLearningSpikeDB(t, path)
	requireSpikeRows(t, db, "MATCH (s:BigBrainSchema) RETURN s.version;", nil, []any{"999"})
	requireSpikeRows(t, db, "MATCH (h:LearningHead) RETURN h.knowledge_id,h.revision;", nil, []any{"future", int64(5)})
	if !reflect.DeepEqual(tables(), wantTables) || !reflect.DeepEqual(columns(), wantColumns) {
		t.Fatal("unsupported database catalog changed")
	}
}

// A supported export restores directly to its own catalog before Store opens
// it. Exercise native list columns and the reserved dependency relationship
// with populated rows, independently of the historical v4 upgrade fixture.
func TestLearningMigrationExportImport(t *testing.T) {
	dir := t.TempDir()
	db := openTestStoreWithMaxDBSize(t, filepath.Join(dir, "source.lbug"), raceSafeMaxDBSize)
	for _, statement := range []string{
		"CREATE (:Memory {id:'ev',scope:'project:A',text:'Checked package',source:'Check',memory_type:'observation',status:'active',evidence_origin:'tool_result',evidence_group_id:'run1'});",
		"CREATE (:Memory {id:'episode',scope:'project:A',text:'Install package',source:'Request',memory_type:'episodic',status:'active'});",
		"CREATE (:LearningExperience {id:'episode',scope:'project:A',task_id:'task',evidence_ids:['ev'],payload:'{}'});",
		"CREATE (:LearningAttempt {id:'attempt',scope:'project:A',experience_id:'episode',evidence_ids:[],payload:'{}'});",
		"CREATE (:LearningOutcome {id:'assessment',scope:'project:A',target_kind:'attempt',target_id:'attempt',execution_id:'run1',verification_evidence_ids:['ev'],utility_evidence_ids:[],payload:'{}'});",
		"CREATE (:LearningHead {knowledge_id:'lesson',scope:'project:A',revision:1});",
		"CREATE (:LearningRevision {id:'lesson',scope:'project:A',knowledge_id:'lesson',revision:1,lifecycle:'qualified',required_support:1,payload:'{}'});",
		"MATCH (v:LearningRevision {id:'lesson'}), (e:Memory {id:'ev'}) CREATE (v)-[:LearningSupport {scope:'project:A'}]->(e);",
		"CREATE (:LearningHead {knowledge_id:'portable',scope:'global',revision:1});",
		"CREATE (:LearningRevision {id:'portable',scope:'global',knowledge_id:'portable',revision:1,lifecycle:'qualified',required_support:0,payload:'{}'});",
		"MATCH (p:LearningRevision {id:'portable'}), (v:LearningRevision {id:'lesson'}) CREATE (p)-[:LearningPublication {scope:'project:A'}]->(v);",
		"CREATE (:Memory {id:'conflict',scope:'project:A',memory_type:'reconciliation',status:'active'});",
		"MATCH (r:Memory {id:'conflict'}), (a:LearningRevision {id:'portable'}), (b:LearningRevision {id:'lesson'}) CREATE (r)-[:LearningClaim {scope:'project:A',side:'supporting'}]->(a),(r)-[:LearningClaim {scope:'project:A',side:'contrary'}]->(b);",
		"CREATE (:Memory {id:'contrary',scope:'project:A',memory_type:'observation',status:'invalidated'});",
		"MATCH (v:LearningRevision {id:'lesson'}), (m:Memory {id:'contrary'}), (o:LearningOutcome {id:'assessment'}) SET v.required_contrary=1,v.required_assessments=1,v.material_stale=true CREATE (v)-[:LearningCounterevidence {scope:'project:A'}]->(m),(v)-[:LearningAssessmentSupport {scope:'project:A',verification_count:1}]->(o);",
		"CREATE (:LearningPublicationNotice {id:'project:A/knowledge_revision/portable',publication_id:'portable',scope:'project:A',publication_kind:'knowledge_revision'});",
	} {
		spikeQuery(t, db, statement, nil)
	}
	// Leave application tables empty to cover both empty and populated data.
	query := func() [][][]any {
		return [][][]any{
			spikeQuery(t, db, "MATCH (e:LearningExperience) RETURN e.id,e.scope,e.evidence_ids,e.payload;", nil),
			spikeQuery(t, db, "MATCH (a:LearningAttempt) RETURN a.id,a.experience_id,a.evidence_ids;", nil),
			spikeQuery(t, db, "MATCH (o:LearningOutcome) RETURN o.id,o.target_id,o.verification_evidence_ids,o.utility_evidence_ids;", nil),
			spikeQuery(t, db, "MATCH (v:LearningRevision)-[s:LearningSupport]->(e:Memory) RETURN v.knowledge_id,v.revision,v.lifecycle,v.required_support,s.scope,e.id,e.evidence_origin,e.evidence_group_id;", nil),
			spikeQuery(t, db, "MATCH (p:LearningRevision)-[d:LearningPublication]->(v:LearningRevision) RETURN p.id,p.scope,d.scope,v.id,v.revision;", nil),
			spikeQuery(t, db, "MATCH (r:Memory)-[c:LearningClaim]->(v:LearningRevision) RETURN r.id,c.scope,c.side,v.knowledge_id,v.revision ORDER BY c.side;", nil),
			spikeQuery(t, db, "MATCH (m:Memory)<-[c:LearningCounterevidence]-(v:LearningRevision)-[d:LearningAssessmentSupport]->(o:LearningOutcome) RETURN m.id,c.scope,v.id,v.required_contrary,v.required_assessments,v.material_stale,d.scope,d.verification_count,d.utility_count,o.id;", nil),
			spikeQuery(t, db, "MATCH (n:LearningPublicationNotice) RETURN n.id,n.publication_id,n.scope,n.publication_kind;", nil),
		}
	}
	want := query()
	archive := "'" + strings.ReplaceAll(filepath.Join(dir, "archive"), "'", "''") + "'"
	spikeQuery(t, db, "EXPORT DATABASE "+archive+" (FORMAT='parquet');", nil)
	db.Close()
	path := filepath.Join(dir, "imported.lbug")
	db = openLearningSpikeDB(t, path)
	spikeQuery(t, db, "IMPORT DATABASE "+archive+";", nil)
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	if got := query(); !reflect.DeepEqual(got, want) {
		t.Fatalf("restored graph differs: got %v, want %v", got, want)
	}
}

package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func adviceRequest(goal string) protocol.TaskAdviceRequest {
	return protocol.TaskAdviceRequest{Scope: "project:A", TaskID: "current", Goal: goal, Context: protocol.TaskContext{"target.os": "linux"},
		ContextOrigins: map[string]protocol.ContextOrigin{"target.os": {Origin: "user_statement", Source: "Task description"}}, MaxItems: 5, MaxContentBytes: 8192}
}

func putAdviceFixture(t *testing.T, db *Store, scope, id, statement string, cond protocol.Condition, source string) {
	t.Helper()
	approval := protocol.ReviewAttribution{Reviewer: "operator", PolicyVersion: "assisted-v1", ReviewedAt: "2026-11-30T13:00:00Z"}
	v := protocol.KnowledgeRevision{ContractVersion: 1, Kind: "knowledge_revision", KnowledgeID: id, Scope: scope, Revision: 1, Lifecycle: "qualified", KnowledgeKind: "warning", Statement: statement,
		AppliesWhen: cond, ExcludedWhen: []protocol.Condition{}, VerificationRecipe: []string{"Run the installation check."}, ApprovedSource: "Qualification trial", Review: approval}
	raw, err := protocol.CanonicalLearningJSON(v)
	if err != nil {
		t.Fatal(err)
	}
	required := int64(1)
	if scope == "global" {
		required = 0
	}
	spikeQuery(t, db, `CREATE (:LearningHead {scope:$scope,knowledge_id:$id,revision:1}),
(:LearningRevision {id:$id,knowledge_id:$id,scope:$scope,revision:1,lifecycle:'qualified',payload:$raw,required_support:$required,required_contrary:0,required_assessments:0,search_terms:CAST($terms AS STRING[])});`, map[string]any{"scope": scope, "id": id, "raw": string(raw), "terms": adviceTerms(statement), "required": required})
	if scope != "global" {
		review := protocol.QualificationReview{ID: id, Scope: scope, Decision: "accept", Rationale: "Measured the effect", AllowedScope: scope, AllowedKinds: []string{"warning"}, ReviewerOrigin: "authorized_agent", ReviewAttribution: approval}
		r, err := protocol.CanonicalLearningJSON(review)
		if err != nil {
			t.Fatal(err)
		}
		spikeQuery(t, db, "CREATE (:LearningReview {id:$id,scope:$scope,decision:'accept',payload:$raw});", map[string]any{"scope": scope, "id": id, "raw": string(r)})
		spikeQuery(t, db, "MATCH(v:LearningRevision {id:$id}),(m:Memory {id:$source,scope:$scope}) CREATE (v)-[:LearningSupport {scope:$scope}]->(m);", map[string]any{"scope": scope, "id": id, "source": source})
	}
}

func TestAdviceRefillScopeTiesAndReadOnly(t *testing.T) {
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	q := newQualificationFixture(t, nil) // a high-relevance draft with no revision
	source := q.source
	linux := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	darwin := protocol.Condition{Field: "target.os", Op: "eq", Value: "darwin"}
	missing := protocol.Condition{Field: "native_library.available", Op: "eq", Value: false}
	r := adviceRequest("amethyst clean installation")
	for i := range 18 {
		putAdviceFixture(t, q.db, r.Scope, fmt.Sprintf("prefix-%02d", i), "Amethyst clean installation", darwin, source)
	}
	putAdviceFixture(t, q.db, r.Scope, "conditional", "Amethyst clean installation", missing, source)
	putAdviceFixture(t, q.db, r.Scope, "valid-b", "Amethyst installation", linux, source)
	putAdviceFixture(t, q.db, r.Scope, "valid-a", "Amethyst installation", linux, source)
	putAdviceFixture(t, q.db, r.Scope, "past-head", "Amethyst clean installation", linux, source)
	spikeQuery(t, q.db, "MATCH (v:LearningRevision {id:'past-head'}) SET v.lifecycle='superseded';", nil)
	putAdviceFixture(t, q.db, "global", "public", "Amethyst installation", linux, "")
	foreign := recordForTest(t, q.db, protocol.RecordRequest{Scope: "project:B", Key: "hidden", Text: "No access", Source: "B report"})
	putAdviceFixture(t, q.db, "project:B", "secret", "Amethyst clean installation", linux, foreign.ID)
	raw := protocol.QueryRequest{Scope: r.Scope, Text: "amethyst", Mode: "text"}
	rawBefore := queryForTest(t, q.db, raw)
	counts := func() []int64 {
		var result []int64
		for _, table := range []string{"Receipt", "LearningApplication", "LearningApplicationEvent", "LearningOutcome", "FeedbackEvent"} {
			result = append(result, spikeQuery(t, q.db, "MATCH (n:"+table+") RETURN count(*);", nil)[0][0].(int64))
		}
		return result
	}
	before := counts()
	limited, err := q.db.taskAdvice(r, 8, 16, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(limited.Reasons, "CANDIDATE_BUDGET_EXHAUSTED") || slices.Contains(limited.Reasons, "NO_APPLICABLE_KNOWLEDGE") {
		t.Fatalf("exhausted inspection: %+v", limited)
	}
	for _, it := range limited.Items {
		if it.Disposition == "recommended" {
			t.Fatalf("ineligible prefix was recommended: %+v", it)
		}
	}
	all, err := q.db.TaskAdvice(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Items) < 3 || all.Items[0].KnowledgeID != "valid-a" || all.Items[1].KnowledgeID != "valid-b" ||
		all.Items[0].Disposition != "recommended" || all.Items[2].Disposition != "conditional" || !slices.Equal(all.Items[2].MissingFields, []string{"native_library.available"}) ||
		!slices.Contains(all.Reasons, "RETRIEVAL_FALLBACK") || slices.Contains(all.Reasons, "CANDIDATE_BUDGET_EXHAUSTED") {
		t.Fatalf("refilled selection with stable ties: %+v", all)
	}
	data, _ := json.Marshal(all)
	for _, hidden := range []string{"past-head", "secret", q.review.ProposalID, "public"} {
		if strings.Contains(string(data), hidden) {
			t.Fatalf("out-of-scope or unqualified record leaked: %s", hidden)
		}
	}
	r.IncludeGlobal = true
	public, err := q.db.TaskAdvice(r)
	if err != nil || public.Items[0].KnowledgeID != "public" {
		t.Fatalf("public choice: %+v %v", public, err)
	}
	if !reflect.DeepEqual(rawBefore, queryForTest(t, q.db, raw)) || !slices.Equal(counts(), before) {
		t.Fatal("advice changed raw query or created usage/assessment/receipt records")
	}
}

func TestAdviceRelevanceAndIndependentPublicState(t *testing.T) {
	q := newQualificationFixture(t, nil)
	linux := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	source := recordForTest(t, q.db, protocol.RecordRequest{Scope: q.review.Scope, Key: "heliotrope", Text: "Heliotrope package loader failure", Source: "Trial"})
	putAdviceFixture(t, q.db, q.review.Scope, "local", "Inspect the deployed shared object", linux, source.ID)
	putAdviceFixture(t, q.db, "global", "portable", "Install the portable bundle", linux, "")
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	r := adviceRequest("heliotrope")
	indirect, err := q.db.TaskAdvice(r)
	if err != nil || len(indirect.Items) != 1 || indirect.Items[0].KnowledgeID != "local" || indirect.Items[0].Disposition != "recommended" {
		t.Fatalf("eligible one-hop original failed: %+v %v", indirect, err)
	}
	r.Goal = "unrelated botanical taxonomy"
	raw, err := q.db.TaskAdvice(r)
	if err != nil || len(raw.Items) != 0 || !slices.Contains(raw.Reasons, "NO_APPLICABLE_KNOWLEDGE") {
		t.Fatalf("irrelevant text-only revision: %+v, %v", raw, err)
	}
	model := filepath.Join(t.TempDir(), "embeddings.txt")
	if err := os.WriteFile(model, []byte("3 2\ncarregar 1 0\ndeployed 1 0\nportable 0 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIGBRAIN_EMBEDDINGS", model)
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "0.8")
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	r.Goal = "carregar"
	semantic, err := q.db.TaskAdvice(r)
	if err != nil || len(semantic.Items) != 1 || semantic.Items[0].KnowledgeID != "local" || slices.Contains(semantic.Reasons, "RETRIEVAL_FALLBACK") {
		t.Fatalf("vector-only relevance: %+v, %v", semantic, err)
	}
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	r = adviceRequest("portable")
	r.Scope, r.IncludeGlobal = "project:B", true
	before, err := q.db.TaskAdvice(r)
	if err != nil || len(before.Items) != 1 || before.Items[0].KnowledgeID != "portable" {
		t.Fatalf("eligible public record: %+v %v", before, err)
	}
	legacy, err := q.db.TaskAdviceV1(r)
	if err != nil || len(legacy.Items) != 1 || legacy.Items[0].TransferResults != nil || legacy.ContentBytes >= before.ContentBytes {
		t.Fatalf("legacy public packet: %+v, %v", legacy, err)
	}
	previousBudget := r
	previousBudget.MaxContentBytes = legacy.ContentBytes
	compatible, err := q.db.TaskAdviceV1(previousBudget)
	if err != nil || !reflect.DeepEqual(legacy, compatible) {
		t.Fatalf("legacy packet no longer fits its original budget: %+v, %v", compatible, err)
	}
	if _, err := q.db.Delete(protocol.MemoryWriteRequest{Scope: q.review.Scope, ID: source.ID, Key: "erase-origin"}); err != nil {
		t.Fatal(err)
	}
	after, err := q.db.TaskAdvice(r)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("private deletion changed public advice: %+v, %v", after, err)
	}
	r = adviceRequest("deployed")
	stale, err := q.db.TaskAdvice(r)
	if err != nil || len(stale.Items) != 1 || stale.Items[0].Disposition != "withheld" || !slices.Contains(stale.Items[0].Reasons, "EVIDENCE_STALE") {
		t.Fatalf("stale local support: %+v %v", stale, err)
	}
}

func TestAdviceFindsConflictBeyondPageAndHonorsLimit(t *testing.T) {
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	q := newQualificationFixture(t, nil)
	r := adviceRequest("lithium carrier")
	r.MaxItems = 1
	linux := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	second := recordForTest(t, q.db, protocol.RecordRequest{Scope: r.Scope, Key: "unrelated-check", Text: "Consult vendor documentation", Source: "Other trial"})
	putAdviceFixture(t, q.db, r.Scope, "visible", "Lithium carrier", linux, q.source)
	putAdviceFixture(t, q.db, r.Scope, "outside-page", "Use the vendor configuration", linux, second.ID)
	conf := reconcileConflictFixture(t, q.db, r.Scope, "new-dispute", q.source, second.ID, "disputed", "", false)
	a, err := q.db.taskAdvice(r, 1, 16, nil, nil)
	if err != nil || len(a.Items) != 1 || a.Items[0].Disposition != "withheld" || !slices.Contains(a.Items[0].ConflictIDs, conf) {
		t.Fatalf("cross-family conflict: %+v %v", a, err)
	}
	a, err = q.db.taskAdvice(r, 128, 0, nil, nil)
	if err != nil || len(a.Items) != 1 || a.Items[0].Disposition != "withheld" || !slices.Contains(a.Reasons, "CANDIDATE_BUDGET_EXHAUSTED") {
		t.Fatalf("partial conflict expansion: %+v %v", a, err)
	}
}

func TestAdviceMigrationBackfillsStatementsOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v12.lbug")
	db := openLearningSpikeDB(t, path)
	for _, migration := range migrations[:12] {
		for _, stmt := range migration {
			spikeQuery(t, db, stmt, nil)
		}
	}
	spikeQuery(t, db, "MATCH(s:BigBrainSchema) SET s.version='12';", nil)
	valid := protocol.KnowledgeRevision{ContractVersion: 1, Kind: "knowledge_revision", KnowledgeID: "known", Scope: "project:A", Revision: 1, Lifecycle: "qualified", KnowledgeKind: "lesson", Statement: "Linux loader Linux", ApprovedSource: "PrivateToken", Review: protocol.ReviewAttribution{Reviewer: "operator", PolicyVersion: "assisted-v1", ReviewedAt: "2026-11-30T13:00:00Z"}, AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{}, VerificationRecipe: []string{"Run the package."}}
	raw, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ id, payload string }{{"known", string(raw)}, {"unknown", `{}`}, {"corrupt", `not json`}, {"partial", `{"statement":"Linux","verification_recipe":3}`}} {
		spikeQuery(t, db, "CREATE (:LearningRevision {id:$id,scope:'project:A',knowledge_id:$id,revision:1,lifecycle:'qualified',payload:$payload});", map[string]any{"id": tc.id, "payload": tc.payload})
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	requireSpikeRows(t, db, "MATCH(v:LearningRevision) RETURN v.id,v.search_terms ORDER BY v.id;", nil, []any{"corrupt", nil}, []any{"known", []any{"linux", "loader"}}, []any{"partial", nil}, []any{"unknown", nil})
}

func TestAdviceWithholdsMalformedImportWithoutLosingOtherRevisions(t *testing.T) {
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	q := newQualificationFixture(t, nil)
	r := adviceRequest("amber")
	linux := protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}
	for _, id := range []string{"good", "bad-recipe", "bad-grant", "oversized"} {
		putAdviceFixture(t, q.db, r.Scope, id, "Amber package", linux, q.source)
	}
	spikeQuery(t, q.db, `MATCH (v:LearningRevision {id:'bad-recipe'}) SET v.payload=$bad;`, map[string]any{"bad": `{"statement":"Amber","verification_recipe":3}`})
	spikeQuery(t, q.db, `MATCH (v:LearningReview {id:'bad-grant'}) SET v.payload=$bad;`, map[string]any{"bad": `{"decision":"accept","allowed_scope":"project:B"}`})
	spikeQuery(t, q.db, `MATCH (v:LearningRevision {id:'oversized'}) SET v.payload=$padding + v.payload;`, map[string]any{"padding": strings.Repeat(" ", protocol.MaxLearningBytes)})
	res, err := q.db.TaskAdvice(r)
	if err != nil || len(res.Items) != 4 {
		t.Fatalf("partially imported page: %+v, %v", res, err)
	}
	for _, it := range res.Items {
		if it.KnowledgeID == "good" {
			if it.Disposition != "recommended" {
				t.Fatalf("valid neighbor lost: %+v", it)
			}
		} else if it.Disposition != "withheld" || !slices.Contains(it.Reasons, "LEGACY_UNQUALIFIED") {
			t.Fatalf("unqualified import: %+v", it)
		}
	}
}

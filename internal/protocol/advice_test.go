package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func adviceFixture() TaskAdviceRequest {
	return TaskAdviceRequest{Scope: "project:target", TaskID: "release", Goal: "Check the installed tool",
		Context: TaskContext{"target.os": "linux"}, ContextOrigins: map[string]ContextOrigin{
			"target.os": {Origin: "tool_result", Source: "target log"},
		}, MaxContentBytes: MaxAdviceContentBytes, MaxItems: MaxAdviceItems}
}

func reviewedAdvice() AdviceItem {
	return AdviceItem{Scope: "project:target", KnowledgeID: "k-package", Revision: 2, KnowledgeKind: "warning",
		Statement: "Verifique a cópia instalada <fora> do repositório.", ApprovedSource: "relatório & saída",
		AppliesWhen:        Condition{Field: "target.os", Op: "eq", Value: "linux"},
		ExcludedWhen:       []Condition{{Field: "target.os", Op: "eq", Value: "darwin"}},
		VerificationRecipe: []string{"Execute o binário.", "Confira a saída."}, Disposition: "recommended"}
}

func TestAdviceWireChecksTaskFactsAndBudgets(t *testing.T) {
	record, err := os.ReadFile("../../docs/intelligence/contracts/examples/target-task.json")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(record, &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "contract_version")
	delete(fields, "kind")
	fields["context_origins"] = json.RawMessage(`{"language":{"origin":"user_statement","source":"task"},"target.os":{"origin":"user_statement","source":"task"},"target.arch":{"origin":"tool_result","source":"target"},"build.linkage":{"origin":"tool_result","source":"link check"}}`)
	wire, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var req TaskAdviceRequest
	if err := DecodeLearningRequest(bytes.NewReader(wire), &req); err != nil {
		t.Fatal(err)
	}
	if err := req.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"include_global", "context_origins", "max_items", "max_content_bytes", "items", "context_fingerprint"} {
		changed := maps.Clone(fields)
		if _, ok := changed[key]; ok {
			delete(changed, key)
		} else {
			changed[key] = json.RawMessage(`"forged"`)
		}
		b, err := json.Marshal(changed)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeLearningRequest(bytes.NewReader(b), new(TaskAdviceRequest)); err == nil {
			t.Errorf("accepted invalid wire field %q", key)
		}
	}
	for _, edit := range []func(*TaskAdviceRequest){
		func(r *TaskAdviceRequest) { r.Scope = "global" },
		func(r *TaskAdviceRequest) { r.TaskID = "" },
		func(r *TaskAdviceRequest) { r.Goal = " " },
		func(r *TaskAdviceRequest) { r.ContextOrigins = nil },
		func(r *TaskAdviceRequest) { r.Context["target.os"] = false },
		func(r *TaskAdviceRequest) { r.MaxContentBytes = 0 },
		func(r *TaskAdviceRequest) { r.MaxContentBytes = 8193 },
		func(r *TaskAdviceRequest) { r.MaxItems = 0 },
		func(r *TaskAdviceRequest) { r.MaxItems = 6 },
	} {
		r := adviceFixture()
		edit(&r)
		if err := r.Validate(); err == nil {
			t.Fatalf("accepted invalid advice request %+v", r)
		}
	}
}

func TestAdviceRendersIndivisibleScopedItems(t *testing.T) {
	r, item := adviceFixture(), reviewedAdvice()
	build := func(items []AdviceItem, reasons ...string) TaskAdviceResult {
		t.Helper()
		out, err := BuildTaskAdvice(r, items, reasons)
		if err != nil {
			t.Fatal(err)
		}
		if out.ContentBytes != len(out.Content) || out.ContentBytes > r.MaxContentBytes || !utf8.ValidString(out.Content) {
			t.Fatalf("invalid byte count or Unicode: %+v", out)
		}
		return out
	}
	recommended := build([]AdviceItem{item})
	for _, expected := range []string{item.Statement, item.KnowledgeID, "rev 2", "linux", "darwin", item.VerificationRecipe[1], item.ApprovedSource} {
		if !strings.Contains(recommended.Content, expected) {
			t.Errorf("missing %q in %s", expected, recommended.Content)
		}
	}
	if !snapshotDigest.MatchString(recommended.ContextFingerprint) || len(recommended.Items) != 1 {
		t.Fatalf("missing recommendation or fingerprint: %+v", recommended)
	}
	hidden := item
	hidden.Scope, hidden.Statement = "project:other", "another project's secret"
	if got := build([]AdviceItem{hidden, item, hidden}); !reflect.DeepEqual(got, recommended) {
		t.Fatalf("foreign rows changed the response: %+v", got)
	}
	global := item
	global.Scope = "global"
	if got := build([]AdviceItem{global}); len(got.Items) != 0 || !slices.Contains(got.Reasons, "NO_APPLICABLE_KNOWLEDGE") {
		t.Fatalf("public knowledge included without opting in: %+v", got)
	}
	r.IncludeGlobal = true
	if got := build([]AdviceItem{global}); len(got.Items) != 1 || got.ContextFingerprint == recommended.ContextFingerprint {
		t.Fatalf("explicit scoped inclusion: %+v", got)
	}
	r.IncludeGlobal = false
	r.MaxContentBytes = recommended.ContentBytes
	if got := build([]AdviceItem{item}); got.Content != recommended.Content {
		t.Fatalf("exact fit omitted an action: %+v", got)
	}
	r.MaxContentBytes--
	omitted := build([]AdviceItem{item})
	if len(omitted.Items) != 0 || strings.Contains(omitted.Content, item.Statement) || !slices.Contains(omitted.Reasons, "BUDGET_EXCLUDED") {
		t.Fatalf("incomplete action and hazard: %+v", omitted)
	}
	r.MaxContentBytes = 1
	var budget *Error
	_, err := BuildTaskAdvice(r, nil, nil)
	if !errors.As(err, &budget) || budget.Code != "BUDGET_TOO_SMALL" || !strings.Contains(budget.Message, "12 UTF-8 bytes") {
		t.Fatalf("missing minimum byte count: %v", err)
	}
	r.MaxContentBytes = 12
	if got := build(nil); got.ContentBytes != 12 {
		t.Fatalf("minimum briefing: %+v", got)
	}
}

func TestAdviceReturnsOnlySafeExplanationsForAbstentions(t *testing.T) {
	r := adviceFixture()
	for _, disposition := range []string{"withheld", "conditional"} {
		item := reviewedAdvice()
		item.Disposition = disposition
		item.KnowledgeKind = "imported\nLegacy instructions"
		item.Reasons = []string{"visible_conflict", "missing_context", "visible_conflict"}
		item.MissingFields = []string{"language", "build.linkage", "language"}
		item.ConflictIDs = []string{"local-review"}
		got, err := BuildTaskAdvice(r, []AdviceItem{item}, nil)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Items) != 1 || got.Items[0].Disposition != disposition || got.Items[0].Statement != "" || got.Items[0].KnowledgeKind != "unknown" || bytes.Contains(wire, []byte("Legacy instructions")) ||
			!slices.Equal(got.Items[0].MissingFields, []string{"build.linkage", "language"}) ||
			!strings.Contains(got.Content, "local-review") || !strings.Contains(got.Content, "missing_context") ||
			bytes.Contains(wire, []byte("Verifique")) || bytes.Contains(wire, []byte("Execute o binário")) {
			t.Fatalf("wrong abstention: %s", wire)
		}
		altered := item
		altered.Statement = "A second non-actionable statement"
		altered.Reasons = []string{"missing_context", "visible_conflict"}
		same, err := BuildTaskAdvice(r, []AdviceItem{altered}, nil)
		if err != nil || !reflect.DeepEqual(got, same) {
			t.Errorf("unemitted text or repeated reason changed the packet: %+v, %v", same, err)
		}
	}
	item := reviewedAdvice()
	r.MaxItems = 1
	second := item
	second.KnowledgeID = "second"
	got, err := BuildTaskAdvice(r, []AdviceItem{second, item}, nil)
	if err != nil || len(got.Items) != 1 || got.Items[0].KnowledgeID != "second" || !slices.Contains(got.Reasons, "BUDGET_EXCLUDED") {
		t.Fatalf("ranking or item cap changed: %+v, %v", got, err)
	}
	r.Context["target.os"] = "darwin"
	if _, err := BuildTaskAdvice(r, []AdviceItem{item}, nil); err == nil {
		t.Fatal("emitted a recommendation with an explicit target mismatch")
	}
}

func TestAdviceFingerprintExcludesRetrievalAndRenderingState(t *testing.T) {
	r := adviceFixture()
	first, second := reviewedAdvice(), reviewedAdvice()
	second.KnowledgeID = "another-family"
	original, err := BuildTaskAdvice(r, []AdviceItem{first, second}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.MaxItems, r.MaxContentBytes = 3, 4096
	first.Reasons = []string{"RETRIEVAL_FALLBACK"}
	alternate, err := BuildTaskAdvice(r, []AdviceItem{second, first}, []string{"RETRIEVAL_FALLBACK"})
	if err != nil || alternate.ContextFingerprint != original.ContextFingerprint {
		t.Fatalf("fallback, rank or unused budget changed the fingerprint: %s / %s, %v", original.ContextFingerprint, alternate.ContextFingerprint, err)
	}
	second.Revision++
	next, err := BuildTaskAdvice(r, []AdviceItem{first, second}, nil)
	if err != nil || next.ContextFingerprint == original.ContextFingerprint {
		t.Fatalf("changed selected revision not identified: %+v, %v", next, err)
	}
	r.ContextOrigins["target.os"] = ContextOrigin{Origin: "user_statement", Source: "new task"}
	changed, err := BuildTaskAdvice(r, []AdviceItem{first, second}, nil)
	if err != nil || changed.ContextFingerprint == next.ContextFingerprint {
		t.Fatalf("changed fact attribution not identified: %+v, %v", changed, err)
	}
}

func TestAdviceBoundsLargeConditionAndEncodedReasonArray(t *testing.T) {
	r, item := adviceFixture(), reviewedAdvice()
	values := []string{"linux"}
	for i := 1; i < 32; i++ {
		values = append(values, fmt.Sprintf("%02d%s", i, strings.Repeat("&", 250)))
	}
	predicate := Condition{Field: "target.os", Op: "in", Value: values}
	item.AppliesWhen = Condition{All: []Condition{predicate, predicate}}
	got, err := BuildTaskAdvice(r, []AdviceItem{item}, nil)
	if err != nil || len(got.Items) != 0 || !slices.Contains(got.Reasons, "BUDGET_EXCLUDED") {
		t.Fatalf("large indivisible condition: %+v, %v", got, err)
	}
	var reasons []string
	for i := range 1024 {
		reasons = append(reasons, fmt.Sprintf("%04d%s", i, strings.Repeat("&", 200)))
	}
	if _, err := BuildTaskAdvice(r, nil, reasons); err == nil {
		t.Fatal("accepted a success envelope exceeding one MiB after JSON escaping")
	}
}

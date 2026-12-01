package protocol

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestPreferenceDeclareWire(t *testing.T) {
	data, err := os.ReadFile("../../docs/intelligence/contracts/examples/preference-declaration.json")
	if err != nil {
		t.Fatal(err)
	}
	var r PreferenceDeclareRequest
	if err := DecodeLearningRequest(bytes.NewReader(data), &r); err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"expected_revision", "user_id", "scope", "source", "origin", "applies_when", "excluded_when"} {
		missing := maps.Clone(fields)
		delete(missing, field)
		b, err := json.Marshal(missing)
		if err != nil {
			t.Fatal(err)
		}
		if DecodeLearningRequest(bytes.NewReader(b), new(PreferenceDeclareRequest)) == nil {
			t.Errorf("missing %q accepted", field)
		}
	}
	for _, bad := range []string{"null", "0.0", `"0"`} {
		fields["expected_revision"] = json.RawMessage(bad)
		b, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		if DecodeLearningRequest(bytes.NewReader(b), new(PreferenceDeclareRequest)) == nil {
			t.Errorf("expected_revision %s accepted", bad)
		}
	}
	for name, change := range map[string]func(*PreferenceDeclareRequest){
		"anonymous":       func(r *PreferenceDeclareRequest) { r.UserID = "" },
		"inferred":        func(r *PreferenceDeclareRequest) { r.Origin = "agent_summary" },
		"unsourced":       func(r *PreferenceDeclareRequest) { r.Source = " " },
		"foreign scope":   func(r *PreferenceDeclareRequest) { r.Scope = "other" },
		"supplied ID":     func(r *PreferenceDeclareRequest) { r.PreferenceID = "family" },
		"missing ID":      func(r *PreferenceDeclareRequest) { r.ExpectedRevision = 1 },
		"negative head":   func(r *PreferenceDeclareRequest) { r.ExpectedRevision = -1 },
		"missing array":   func(r *PreferenceDeclareRequest) { r.ExcludedWhen = nil },
		"oversized topic": func(r *PreferenceDeclareRequest) { r.Topic = strings.Repeat("é", 129) },
		"oversized value": func(r *PreferenceDeclareRequest) { r.Value = strings.Repeat("é", 257) },
		"control in key":  func(r *PreferenceDeclareRequest) { r.Key = "first\nsecond" },
	} {
		invalid := r
		change(&invalid)
		if err := invalid.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	r.Scope, r.PreferenceID, r.ExpectedRevision = "global", "family", 1
	r.Value = strings.Repeat("é", 256)
	if err := r.Validate(); err != nil {
		t.Fatalf("valid correction: %v", err)
	}
}

func TestPreferenceReadDeleteAndRevision(t *testing.T) {
	r := PreferenceRevision{ID: "p", Revision: 1, Scope: "global", UserID: "reader", Topic: "language",
		Origin: "explicit_user", Source: "user message", Value: "Rust", ExcludedWhen: []Condition{}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*PreferenceRevision){
		"missing ID": func(r *PreferenceRevision) { r.ID = "" },
		"ordinal":    func(r *PreferenceRevision) { r.Revision = 0 },
		"origin":     func(r *PreferenceRevision) { r.Origin = "legacy" },
		"condition":  func(r *PreferenceRevision) { r.AppliesWhen = &Condition{} },
	} {
		invalid := r
		change(&invalid)
		if err := invalid.Validate(); err == nil {
			t.Errorf("revision with invalid %s accepted", name)
		}
	}
	read := PreferenceReadRequest{Scope: r.Scope, UserID: r.UserID, PreferenceID: r.ID}
	if err := read.Validate(); err != nil {
		t.Fatal(err)
	}
	read.Revision = &r.Revision
	if err := read.Validate(); err != nil {
		t.Fatal(err)
	}
	r.Revision = 0
	if read.Validate() == nil {
		t.Error("read accepted zero ordinal")
	}
	del := PreferenceDeleteRequest{Scope: r.Scope, Key: "erase", UserID: r.UserID, PreferenceID: r.ID, ExpectedRevision: 1}
	if err := del.Validate(); err != nil {
		t.Fatal(err)
	}
	del.ExpectedRevision = 0
	if del.Validate() == nil {
		t.Error("deletion accepted without a positive head")
	}
}

func TestPreferenceAdviceRequiresBoundQuery(t *testing.T) {
	req := PreferenceAdviceRequest{TaskAdviceRequest: adviceFixture()}
	if req.Validate() == nil {
		t.Fatal("specialized advice accepted a missing preference")
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := DecodeLearningRequest(bytes.NewReader(b), new(TaskAdviceRequest)); err != nil {
		t.Fatalf("plain request cannot use original route: %v", err)
	}
	q := PreferenceQuery{UserID: "editor", Topic: "language", CurrentInstruction: "Rust", RepositoryConstraint: "Rust"}
	req.Preference = &q
	b, err = json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var decoded PreferenceAdviceRequest
	if err := DecodeLearningRequest(bytes.NewReader(b), &decoded); err != nil {
		t.Fatal(err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := DecodeLearningRequest(bytes.NewReader(b), new(TaskAdviceRequest)); err == nil {
		t.Error("plain route accepted preference input")
	}
	for _, invalid := range []PreferenceQuery{
		{Topic: "language"}, {UserID: "editor"},
		{UserID: "editor", Topic: "language", CurrentInstruction: " "},
		{UserID: "editor", Topic: "language", RepositoryConstraint: strings.Repeat("é", 257)},
	} {
		req.Preference = &invalid
		if req.Validate() == nil {
			t.Errorf("accepted malformed query %+v", invalid)
		}
	}
}

func TestPreferenceConditions(t *testing.T) {
	predicate := Condition{Field: "language", Op: "eq", Value: "Rust"}
	p := PreferenceRevision{ExcludedWhen: []Condition{}}
	check := func(context TaskContext, state ConditionState, missing ...string) {
		t.Helper()
		out, err := p.Evaluate(context)
		if err != nil || out.State != state || !slices.Equal(out.Missing, missing) {
			t.Fatalf("got %+v, %v; want %s, %v", out, err, state, missing)
		}
	}
	check(TaskContext{}, ConditionMatch)
	p.ExcludedWhen = []Condition{predicate, predicate}
	check(TaskContext{}, ConditionUnknown, "language")
	check(TaskContext{"language": "Rust"}, ConditionMismatch)
	check(TaskContext{"language": "Go"}, ConditionMatch)
	p.AppliesWhen = &Condition{Field: "target.os", Op: "eq", Value: "darwin"}
	check(TaskContext{"language": "Rust"}, ConditionMismatch)
	check(TaskContext{}, ConditionUnknown, "language", "target.os")
	check(TaskContext{"target.os": "linux"}, ConditionMismatch)

	group := Condition{All: slices.Repeat([]Condition{predicate}, 16)}
	p.AppliesWhen = nil
	p.ExcludedWhen = slices.Repeat([]Condition{group}, 4)
	check(TaskContext{}, ConditionUnknown, "language")
	p.AppliesWhen = &predicate
	if _, err := p.Evaluate(TaskContext{}); err == nil {
		t.Error("accepted 65 predicates across applicability and exclusions")
	}
	p.AppliesWhen = nil
	p.ExcludedWhen = slices.Repeat([]Condition{predicate}, 17)
	if _, err := p.Evaluate(TaskContext{}); err == nil {
		t.Error("accepted 17 exclusions without applicability")
	}
	p.ExcludedWhen = []Condition{}
	if _, err := p.Evaluate(nil); err == nil {
		t.Error("accepted invalid task context on an unconditional preference")
	}
}

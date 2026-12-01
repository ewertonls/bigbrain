package protocol

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func procedureFixture(t *testing.T) Procedure {
	t.Helper()
	input, err := os.ReadFile("../../docs/intelligence/contracts/examples/procedure.json")
	if err != nil {
		t.Fatal(err)
	}
	var p Procedure
	if err := DecodeLearningRequest(bytes.NewReader(input), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProcedureCandidateRoundTrip(t *testing.T) {
	p := procedureFixture(t)
	r, _ := candidateFixture(t)
	r.KnowledgeKind, r.Procedure = "procedure", &p
	candidate, err := r.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	record := candidate.Record("p1")
	wire, err := CanonicalLearningJSON(record)
	if err != nil {
		t.Fatal(err)
	}
	var decoded KnowledgeProposalRecord
	if err := DecodeLearningRequest(bytes.NewReader(wire), &decoded); err != nil || !reflect.DeepEqual(record, decoded) {
		t.Fatalf("candidate round trip: %v; %+v", err, decoded)
	}
	revision := KnowledgeRevision{Kind: "knowledge_revision", KnowledgeKind: "procedure", Procedure: &p, Revision: 2}
	wire, err = CanonicalLearningJSON(revision)
	if err != nil {
		t.Fatal(err)
	}
	var rev KnowledgeRevision
	if err := DecodeLearningRequest(bytes.NewReader(wire), &rev); err != nil || !reflect.DeepEqual(revision, rev) {
		t.Fatalf("revision round trip: %v; %+v", err, rev)
	}
	r.Statement = "Inspect {{artifact}}."
	r.VerificationRecipe = []string{"Verify {{line_count}} lines."}
	if err := r.Validate(); err != nil {
		t.Fatalf("declared parameters in common guidance: %v", err)
	}
	r.VerificationRecipe = []string{"Run {{missing}}."}
	if r.Validate() == nil {
		t.Fatal("procedure candidate accepted an undeclared reference in verification guidance")
	}
	r.VerificationRecipe = []string{"Inspect output."}
	r.Statement = "Inspect {{artifact."
	if r.Validate() == nil {
		t.Fatal("procedure candidate accepted an unbalanced reference in the statement")
	}
	r.Statement = "Inspect the installation."
	for _, kind := range []string{"lesson", "warning", "preference"} {
		r.KnowledgeKind = kind
		if r.Validate() == nil {
			t.Fatalf("procedure body accepted on %s", kind)
		}
	}
	r.KnowledgeKind, r.Procedure = "procedure", nil
	if r.Validate() == nil {
		t.Fatal("procedure candidate accepted without steps")
	}
	public := publicFieldsFixture()
	public.KnowledgeKind = "procedure"
	if _, err := public.Canonical(); err == nil {
		t.Fatal("public projection accepted procedure")
	}
}

func TestProcedureStructureAndReferences(t *testing.T) {
	for name, edit := range map[string]func(*Procedure){
		"absent parameter list": func(p *Procedure) { p.Parameters = nil },
		"duplicate parameter":   func(p *Procedure) { p.Parameters = append(p.Parameters, p.Parameters[0]) },
		"unused parameter": func(p *Procedure) {
			p.Parameters = append(p.Parameters, ProcedureParameter{Name: "extra", Type: "boolean", Description: "Extra option"})
			p.ExitChecks = append(p.ExitChecks, "Check {{extra}}.")
		},
		"invalid name":        func(p *Procedure) { p.Parameters[0].Name = "file.name" },
		"unknown type":        func(p *Procedure) { p.Parameters[0].Type = "command" },
		"missing description": func(p *Procedure) { p.Parameters[0].Description = " " },
		"no steps":            func(p *Procedure) { p.Steps = nil },
		"too many steps":      func(p *Procedure) { p.Steps = slices.Repeat(p.Steps[:1], 13) },
		"no observation":      func(p *Procedure) { p.Steps[0].ExpectedObservation = "" },
		"no stop":             func(p *Procedure) { p.Steps[0].StopWhen = "" },
		"no failure action":   func(p *Procedure) { p.Steps[0].OnFailure = "" },
		"long example":        func(p *Procedure) { p.SourceExample = strings.Repeat("é", 1025) },
		"template example":    func(p *Procedure) { p.SourceExample = "Used {{artifact}}." },
		"no exit checks":      func(p *Procedure) { p.ExitChecks = nil },
		"too many checks":     func(p *Procedure) { p.ExitChecks = slices.Repeat(p.ExitChecks, 13) },
		"unknown exit name":   func(p *Procedure) { p.ExitChecks = []string{"Check {{expected}}."} },
		"malformed check":     func(p *Procedure) { p.Steps[0].OnFailure = "Record {{artifact." },
		"encoded size": func(p *Procedure) {
			p.Steps[0].OnFailure = strings.Repeat("<", 1024)
			p.Steps = slices.Repeat(p.Steps, 3)
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := procedureFixture(t)
			edit(&p)
			if err := p.Validate(); err == nil {
				t.Fatalf("accepted invalid procedure")
			}
		})
	}
	for _, text := range []string{"}}", "{{", "{{}}", "{{ artifact }}", "{{missing}}", "{{{artifact}}}", "{{artifact}}}", "}}{{artifact}}", "{{artifact}"} {
		p := procedureFixture(t)
		p.Steps[0].Action += " " + text
		if p.Validate() == nil {
			t.Errorf("malformed reference accepted in %q", text)
		}
	}
	p := procedureFixture(t)
	p.Parameters = []ProcedureParameter{}
	p.Steps = []ProcedureStep{{Action: "Inspect an example with a literal {name}.", ExpectedObservation: "It exists.", StopWhen: "It is missing.", OnFailure: "Report its absence."}}
	p.ExitChecks = []string{"Confirm the file."}
	if err := p.Validate(); err != nil {
		t.Fatalf("parameter-free procedure: %v", err)
	}
}

func TestProcedureBindingsCompatibility(t *testing.T) {
	p := procedureFixture(t)
	p.Parameters = append(p.Parameters, ProcedureParameter{Name: "enabled", Type: "boolean", Description: "Whether this check is enabled."})
	p.Steps[0].StopWhen = "Stop when {{enabled}} is false."
	for _, tc := range []struct {
		bindings ProcedureBindings
		state    ConditionState
		missing  []string
	}{
		{ProcedureBindings{}, ConditionUnknown, []string{"artifact", "enabled", "line_count"}},
		{ProcedureBindings{"artifact": "bin/tool", "enabled": false}, ConditionUnknown, []string{"line_count"}},
		{ProcedureBindings{"line_count": "1"}, ConditionMismatch, nil},
		{ProcedureBindings{"artifact": "bin/tool", "enabled": true, "line_count": json.Number("9223372036854775807"), "other": 2}, ConditionMatch, nil},
	} {
		got, err := p.Evaluate(tc.bindings)
		if err != nil || got.State != tc.state || !slices.Equal(got.Missing, tc.missing) {
			t.Errorf("bindings %+v: got %+v, %v", tc.bindings, got, err)
		}
	}
	for _, invalid := range []ProcedureBindings{
		nil, {"count": json.Number("9223372036854775808")}, {"count": json.Number("1.0")}, {"count": json.Number("1e1")},
		{"count": json.Number("01")}, {"count": float64(1)}, {"name": "a\nb"}, {"bad name": true},
		{"name": strings.Repeat("é", 257)}, {"nested": []any{}}, {"absent": nil},
	} {
		if _, err := p.Evaluate(invalid); err == nil {
			t.Errorf("invalid binding accepted: %+v", invalid)
		}
	}
}

func TestProcedureAdviceWireAndIntegerPrecision(t *testing.T) {
	params := ProcedureBindings{"count": int64(math.MaxInt64), "min": int64(math.MinInt64)}
	req := ProcedureAdviceRequest{TaskAdviceRequest: adviceFixture(), ProcedureParameters: &params,
		Preference: &PreferenceQuery{UserID: "editor", Topic: "language"}}
	if err := req.Validate(); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var decoded ProcedureAdviceRequest
	if err := DecodeLearningRequest(bytes.NewReader(wire), &decoded); err != nil || decoded.Validate() != nil ||
		(*decoded.ProcedureParameters)["count"] != json.Number("9223372036854775807") {
		t.Fatalf("request lost integer precision: %v, %+v", err, decoded)
	}
	if err := DecodeLearningRequest(bytes.NewReader(wire), new(PreferenceAdviceRequest)); err == nil {
		t.Fatal("legacy preference route accepted procedure bindings")
	}
	// The client extracts result from an envelope with ordinary json.Unmarshal.
	packet := TaskAdviceResult{Items: []AdviceItem{{ProcedureParameters: &params}}}
	wire, err = json.Marshal(packet)
	if err != nil {
		t.Fatal(err)
	}
	var received TaskAdviceResult
	if err := json.Unmarshal(wire, &received); err != nil {
		t.Fatal(err)
	}
	got := *received.Items[0].ProcedureParameters
	if got["count"] != json.Number("9223372036854775807") || got["min"] != json.Number("-9223372036854775808") {
		t.Fatalf("response lost integer precision: %+v", got)
	}
	roundTrip, err := json.Marshal(received)
	if err != nil || !bytes.Equal(roundTrip, wire) {
		t.Fatalf("response bytes changed: %s, %v", roundTrip, err)
	}
	req.Preference = nil
	params = ProcedureBindings{}
	if err := req.Validate(); err != nil {
		t.Fatalf("explicit empty parameter object rejected: %v", err)
	}
	req.ProcedureParameters = nil
	if req.Validate() == nil {
		t.Fatal("procedure advice accepted without parameter opt-in")
	}
}

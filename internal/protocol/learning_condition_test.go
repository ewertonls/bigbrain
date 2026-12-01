package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestLearningConditionTruthTable(t *testing.T) {
	osLinux := Condition{Field: "target.os", Op: "eq", Value: "linux"}
	arch := Condition{Field: "target.arch", Op: "in", Value: []any{"arm64", "amd64"}}
	link := Condition{Field: "build.linkage", Op: "eq", Value: "dynamic-native"}
	absent := Condition{Field: "native_library.available", Op: "eq", Value: false}
	facts := TaskContext{"target.os": "linux", "target.arch": "wasm32", "native_library.available": false}
	noExclusions := []Condition{}
	for _, tc := range []struct {
		name     string
		required Condition
		excluded []Condition
		want     ConditionState
	}{
		{"explicit empty exclusions", osLinux, noExclusions, ConditionMatch},
		{"all match", Condition{All: []Condition{osLinux, absent}}, noExclusions, ConditionMatch},
		{"all unknown", Condition{All: []Condition{osLinux, link}}, noExclusions, ConditionUnknown},
		{"all mismatch overrides unknown", Condition{All: []Condition{link, arch}}, noExclusions, ConditionMismatch},
		{"any mismatch", Condition{Any: []Condition{arch}}, noExclusions, ConditionMismatch},
		{"any unknown", Condition{Any: []Condition{arch, link}}, noExclusions, ConditionUnknown},
		{"any match overrides unknown", Condition{Any: []Condition{link, osLinux}}, noExclusions, ConditionMatch},
		{"not match", Condition{Not: &osLinux}, noExclusions, ConditionMismatch},
		{"not mismatch", Condition{Not: &arch}, noExclusions, ConditionMatch},
		{"not unknown", Condition{Not: &link}, noExclusions, ConditionUnknown},
		{"observed false", absent, noExclusions, ConditionMatch},
		{"set contains observed false", Condition{Field: "native_library.available", Op: "in", Value: []any{true, false}}, noExclusions, ConditionMatch},
		{"matching requirement with unknown exclusion", osLinux, []Condition{arch, link}, ConditionUnknown},
		{"definite exclusion overrides both unknowns", link, []Condition{link, absent}, ConditionMismatch},
		{"mismatched requirement with unknown exclusion", arch, []Condition{link}, ConditionMismatch},
		{"all exclusions mismatched", osLinux, []Condition{arch, {Not: &osLinux}}, ConditionMatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := EvaluateConditions(tc.required, tc.excluded, facts)
			if err != nil || got.State != tc.want {
				t.Fatalf("got %+v, %v; want %v", got, err, tc.want)
			}
		})
	}
	got, err := EvaluateConditions(absent, noExclusions, TaskContext{})
	if err != nil || got.State != ConditionUnknown || !slices.Equal(got.Missing, []string{"native_library.available"}) {
		t.Fatalf("unobserved availability: %+v, %v", got, err)
	}
}

func TestLearningConditionPackagingFixture(t *testing.T) {
	const examples = "../../docs/intelligence/contracts/examples/"
	type designRecord struct {
		Kind     string
		Required json.RawMessage `json:"applies_when"`
	}
	var records []designRecord
	data, err := os.ReadFile(examples + "relocatable-package.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	var required Condition
	i := slices.IndexFunc(records, func(r designRecord) bool { return r.Kind == "knowledge_proposal" })
	if i < 0 {
		t.Fatal("fixture lacks proposal")
	}
	if err := DecodeLearningRequest(bytes.NewReader(records[i].Required), &required); err != nil {
		t.Fatal(err)
	}
	var target struct{ Context TaskContext }
	data, err = os.ReadFile(examples + "target-task.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &target); err != nil {
		t.Fatal(err)
	}
	got, err := EvaluateConditions(required, []Condition{}, target.Context)
	if err != nil || got.State != ConditionMatch {
		t.Fatalf("generic packaging fixture: %+v, %v", got, err)
	}

	// E04 narrows the same relocation task to a specific affected platform,
	// version and checked absence. Only change the observed facts between runs.
	linux := Condition{Field: "target.os", Op: "eq", Value: "linux"}
	version := Condition{Field: "library.version", Op: "version_lt", Scheme: "semver", Value: "2.0.0"}
	absent := Condition{Field: "native_library.available", Op: "eq", Value: false}
	check := Condition{All: []Condition{required, linux, version, absent}}
	static := Condition{Field: "build.linkage", Op: "eq", Value: "static"}
	for _, tc := range []struct {
		name, field string
		value       any
		want        ConditionResult
	}{
		{"matching target", "target.os", "linux", ConditionResult{State: ConditionMatch}},
		{"same packaging intent on macOS", "target.os", "macos", ConditionResult{State: ConditionMismatch}},
		{"static library", "build.linkage", "static", ConditionResult{State: ConditionMismatch}},
		{"missing OS", "target.os", nil, ConditionResult{State: ConditionUnknown, Missing: []string{"target.os"}}},
		{"missing linkage", "build.linkage", nil, ConditionResult{State: ConditionUnknown, Missing: []string{"build.linkage"}}},
		{"missing version", "library.version", nil, ConditionResult{State: ConditionUnknown, Missing: []string{"library.version"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			facts := maps.Clone(target.Context)
			facts["library.version"], facts["native_library.available"] = "1.4.1", false
			if tc.value == nil {
				delete(facts, tc.field)
			} else {
				facts[tc.field] = tc.value
			}
			got, err := EvaluateConditions(check, []Condition{static}, facts)
			if err != nil || got.State != tc.want.State || tc.want.Missing != nil && !slices.Equal(got.Missing, tc.want.Missing) {
				t.Fatalf("got %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestLearningConditionSemVerPrecedence(t *testing.T) {
	order := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.2", "1.0.10", "2.0.0", "10.0.0", "100000000000000000000.0.0"}
	for i, a := range order {
		for j, b := range order {
			for _, op := range []string{"version_gte", "version_lt"} {
				condition := Condition{Field: "runtime.version", Op: op, Scheme: "semver", Value: b}
				want := ConditionMismatch
				if (i < j) == (op == "version_lt") {
					want = ConditionMatch
				}
				got, err := EvaluateConditions(condition, []Condition{}, TaskContext{"runtime.version": a})
				if err != nil || got.State != want {
					t.Fatalf("%s %s %s: %+v, %v; want %v", a, op, b, got, err, want)
				}
			}
		}
	}
	condition := Condition{Field: "library.version", Op: "version_gte", Scheme: "semver", Value: "1.0.0+002"}
	got, err := EvaluateConditions(condition, []Condition{}, TaskContext{"library.version": "1.0.0+other"})
	if err != nil || got.State != ConditionMatch {
		t.Fatalf("build metadata changed precedence: %+v, %v", got, err)
	}
	for _, bad := range []string{"1", "1.2", "01.2.3", "1.02.3", "1.2.03", "1.2.3-01", "v1.2.3", "1.2.3+", "1.2.3-a..b", "1.2.3-ß"} {
		got, err := EvaluateConditions(condition, []Condition{}, TaskContext{"library.version": bad})
		if err != nil || got.State != ConditionUnknown {
			t.Errorf("malformed observation %q: %+v, %v", bad, got, err)
		}
		predicate := condition
		predicate.Value = bad
		if err := ValidateConditions(predicate, []Condition{}); err == nil {
			t.Errorf("accepted malformed operand %q", bad)
		}
	}
}

func TestLearningConditionBounds(t *testing.T) {
	p := Condition{Field: "language", Op: "eq", Value: "go"}
	d := p
	for range 7 {
		child := d
		d = Condition{Not: &child}
	}
	leaves := slices.Repeat([]Condition{p}, 16)
	group := Condition{Any: leaves}
	sixtyFour := Condition{All: slices.Repeat([]Condition{group}, 4)}
	values := make([]any, 32)
	for i := range values {
		values[i] = fmt.Sprint(i)
	}
	for _, c := range []Condition{d, sixtyFour, {Field: "language", Op: "in", Value: values}, {Field: "language", Op: "eq", Value: strings.Repeat("é", 128)}} {
		if err := ValidateConditions(c, []Condition{}); err != nil {
			t.Fatalf("rejected at limit: %v", err)
		}
	}
	for _, tc := range []struct {
		name     string
		required Condition
		excluded []Condition
	}{
		{"missing exclusions", p, nil},
		{"missing required", Condition{}, []Condition{}},
		{"empty all", Condition{All: []Condition{}}, []Condition{}},
		{"empty any", Condition{Any: []Condition{}}, []Condition{}},
		{"depth nine", Condition{Not: &d}, []Condition{}},
		{"total across requirement and exclusions", sixtyFour, []Condition{p}},
		{"seventeen exclusions", p, slices.Repeat([]Condition{p}, 17)},
		{"all fanout", Condition{All: append(slices.Clone(leaves), p)}, []Condition{}},
		{"mixed all and predicate", Condition{All: []Condition{p}, Field: "language", Op: "eq", Value: "go"}, []Condition{}},
		{"unknown operator", Condition{Field: "language", Op: "exists", Value: true}, []Condition{}},
		{"unknown field", Condition{Field: "command", Op: "eq", Value: "anything"}, []Condition{}},
		{"wrong field type", Condition{Field: "native_library.available", Op: "eq", Value: "false"}, []Condition{}},
		{"wrong array element type", Condition{Field: "language", Op: "in", Value: []any{"go", true}}, []Condition{}},
		{"duplicate set members", Condition{Field: "language", Op: "in", Value: []any{"go", "go"}}, []Condition{}},
		{"empty set", Condition{Field: "language", Op: "in", Value: []any{}}, []Condition{}},
		{"too many set members", Condition{Field: "language", Op: "in", Value: append(slices.Clone(values), "extra")}, []Condition{}},
		{"scalar byte limit", Condition{Field: "language", Op: "eq", Value: strings.Repeat("é", 129)}, []Condition{}},
		{"version on unversioned field", Condition{Field: "language", Op: "version_lt", Value: "1.2.3", Scheme: "semver"}, []Condition{}},
		{"unnamed version parser", Condition{Field: "runtime.version", Op: "version_gte", Value: "1.2.3"}, []Condition{}},
		{"unsupported version scheme", Condition{Field: "runtime.version", Op: "version_gte", Scheme: "custom", Value: "1.2.3"}, []Condition{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateConditions(tc.required, tc.excluded); err == nil {
				t.Fatal("invalid condition accepted")
			}
		})
	}
}

func TestLearningConditionWireAdmission(t *testing.T) {
	admit := func(input string) (Condition, error) {
		var condition Condition
		if err := DecodeLearningRequest(strings.NewReader(input), &condition); err != nil {
			return condition, err
		}
		return condition, ValidateConditions(condition, []Condition{})
	}
	const valid = `{"any":[{"field":"native_library.available","op":"eq","value":false},{"not":{"field":"target.os","op":"in","value":["macos","linux"]}}]}`
	c, err := admit(valid)
	if err != nil {
		t.Fatal(err)
	}
	out, err := CanonicalLearningJSON(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admit(string(out)); err != nil {
		t.Fatalf("canonical condition %s: %v", out, err)
	}
	for _, s := range []string{
		`{"all":null}`, `{"not":null}`, `{"not":{},"any":[]}`, `{"all":[]}`,
		`{"field":"language","op":"eq","value":null}`, `{"field":"language","op":"in","value":"go"}`,
		strings.Replace(valid, `"not":`, `"not":null,"not":`, 1),
		strings.Replace(valid, `"field":"target.os"`, `"Field":"target.os"`, 1),
		strings.Replace(valid, `"op":"eq"`, `"op":"eq","unspecified":0`, 1),
	} {
		if _, err := admit(s); err == nil {
			t.Errorf("accepted invalid wire condition %s", s)
		}
	}
}

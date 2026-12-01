package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func experienceFixture() ExperienceStartRequest {
	return ExperienceStartRequest{
		Scope: "project:orbit", Key: "start", TaskID: "relocate", Goal: "Run the relocated executable",
		Context:        TaskContext{"native_library.available": false},
		ContextOrigins: map[string]ContextOrigin{"native_library.available": {Origin: "tool_result", Source: "Loader check"}},
		StartedAt:      "2026-11-01T07:00:00.012300-03:00", Producer: Producer{Agent: "host", PromptVersion: "1", Source: "checkpoint"},
		EvidenceIDs: []string{"B", "A"},
	}
}

func evidenceFixture() EvidenceRecordRequest {
	return EvidenceRecordRequest{
		Scope: "project:orbit", Key: "observed", Text: "Library not found", Source: "loader output",
		Origin: "tool_result", EvidenceGroupID: "relocation", ObservedAt: "2026-11-01T07:00:00-03:00",
		CheckReceipt: &CheckReceipt{ExecutionID: "launch", CheckDescription: "Moved executable launches", ArtifactRef: "capture:stderr"},
	}
}

func TestExperienceCanonicalReplayIdentity(t *testing.T) {
	input := experienceFixture()
	canonical, err := input.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	other := experienceFixture()
	other.StartedAt = "2026-11-01t10:00:00.0123000000z"
	other.EvidenceIDs = []string{"A", "B"}
	equivalent, err := other.Canonical()
	if err != nil || !reflect.DeepEqual(equivalent, canonical) || canonical.StartedAt != "2026-11-01T10:00:00.0123Z" {
		t.Fatalf("canonicalization: %+v vs %+v, %v", canonical, equivalent, err)
	}
	if !slices.Equal(input.EvidenceIDs, []string{"B", "A"}) {
		t.Fatalf("input was changed: %v", input.EvidenceIDs)
	}
	body, err := CanonicalLearningJSON(canonical.Record("real-id"))
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]json.RawMessage
	if err := json.Unmarshal(body, &record); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{"kind": `"experience"`, "contract_version": "1", "id": `"real-id"`, "host_session_id": "null", "evidence_ids": `["A","B"]`, "context": `{"native_library.available":false}`} {
		if string(record[field]) != want {
			t.Fatalf("record %s = %s, want %s", field, record[field], want)
		}
	}
	if _, present := record["key"]; present {
		t.Fatalf("write key in experience: %s", body)
	}
	input.EvidenceIDs = []string{}
	canonical, err = input.Canonical()
	if err != nil || canonical.EvidenceIDs == nil {
		t.Fatalf("lost explicit empty IDs: %+v, %v", canonical, err)
	}
}

func TestExperienceAdmission(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*ExperienceStartRequest)
		code string
	}{
		{"global experience", func(r *ExperienceStartRequest) { r.Scope = "global" }, "INVALID_SCOPE"},
		{"blank key", func(r *ExperienceStartRequest) { r.Key = " " }, "INVALID_REQUEST"},
		{"bad ID", func(r *ExperienceStartRequest) { r.TaskID = "x\x00" }, "INVALID_REQUEST"},
		{"oversized goal", func(r *ExperienceStartRequest) { r.Goal = strings.Repeat("é", 8001) }, "INVALID_REQUEST"},
		{"invalid UTF-8", func(r *ExperienceStartRequest) { r.Goal = string([]byte{0xff}) }, "INVALID_REQUEST"},
		{"malformed session ID", func(r *ExperienceStartRequest) { r.HostSessionID = new("") }, "INVALID_REQUEST"},
		{"producer missing source", func(r *ExperienceStartRequest) { r.Producer.Source = " " }, "INVALID_REQUEST"},
		{"invalid model", func(r *ExperienceStartRequest) { r.Producer.Model = new(" ") }, "INVALID_REQUEST"},
		{"missing origin", func(r *ExperienceStartRequest) { r.ContextOrigins = nil }, "INVALID_REQUEST"},
		{"extra origin", func(r *ExperienceStartRequest) { r.ContextOrigins["target.arch"] = ContextOrigin{"agent_summary", "A"} }, "INVALID_REQUEST"},
		{"wrong origin key", func(r *ExperienceStartRequest) {
			r.ContextOrigins = map[string]ContextOrigin{"target.os": {"tool_result", "A"}}
		}, "INVALID_REQUEST"},
		{"unattributed origin", func(r *ExperienceStartRequest) {
			r.ContextOrigins["native_library.available"] = ContextOrigin{"guessed", "B"}
		}, "INVALID_REQUEST"},
		{"bad fact", func(r *ExperienceStartRequest) { r.Context["native_library.available"] = "false" }, "INVALID_REQUEST"},
		{"null IDs", func(r *ExperienceStartRequest) { r.EvidenceIDs = nil }, "INVALID_REQUEST"},
		{"repeated ID", func(r *ExperienceStartRequest) { r.EvidenceIDs = []string{"A", "A"} }, "INVALID_REQUEST"},
		{"too many IDs", func(r *ExperienceStartRequest) { r.EvidenceIDs = make([]string, 101) }, "INVALID_REQUEST"},
		{"oversized canonical body", func(r *ExperienceStartRequest) {
			r.Goal = strings.Repeat("<", 8000)
			r.Producer.Source = strings.Repeat("<", 4096)
		}, "INVALID_REQUEST"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := experienceFixture()
			tc.edit(&r)
			var p *Error
			if err := r.Validate(); !errors.As(err, &p) || p.Code != tc.code {
				t.Fatalf("got %v, want %s", err, tc.code)
			}
		})
	}
}

func TestEvidenceAdmissionAndCanonicalTime(t *testing.T) {
	r := evidenceFixture()
	r.Scope = "global"
	got, err := r.Canonical()
	if err != nil || got.ObservedAt != "2026-11-01T10:00:00Z" || !reflect.DeepEqual(r.CheckReceipt, got.CheckReceipt) {
		t.Fatalf("canonical evidence: %+v, %v", got, err)
	}
	for _, stamp := range []string{
		"today", "2026-02-30T00:00:00Z", "2026-11-01T7:00:00Z", "2026-11-01T07:00:00+24:00",
		"2026-11-01T07:00:00-03:60", "2026-11-01T07:00:00.0000000001Z", "0000-01-01T00:00:00+01:00",
	} {
		r := evidenceFixture()
		r.ObservedAt = stamp
		if err := r.Validate(); err == nil {
			t.Errorf("accepted timestamp %q", stamp)
		}
	}
	for _, edit := range []func(*EvidenceRecordRequest){
		func(r *EvidenceRecordRequest) { r.Scope = "unbound" },
		func(r *EvidenceRecordRequest) { r.Origin = "agent_summary" },
		func(r *EvidenceRecordRequest) { r.Source = strings.Repeat("é", 2049) },
		func(r *EvidenceRecordRequest) { r.CheckReceipt.ExecutionID = "" },
		func(r *EvidenceRecordRequest) { r.CheckReceipt.CheckDescription = " " },
		func(r *EvidenceRecordRequest) { r.CheckReceipt.ArtifactRef = " " },
	} {
		r := evidenceFixture()
		edit(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("accepted evidence %+v", r)
		}
	}
	r.Origin = "user_statement"
	r.CheckReceipt = nil
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureRequiresExplicitNullableWireFields(t *testing.T) {
	check := func(input any, field string, dst any) {
		t.Helper()
		full, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeLearningRequest(bytes.NewReader(full), dst); err != nil {
			t.Fatal(err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(full, &raw); err != nil {
			t.Fatal(err)
		}
		delete(raw, field)
		missing, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeLearningRequest(bytes.NewReader(missing), dst); err == nil {
			t.Errorf("accepted missing %q", field)
		}
	}
	check(experienceFixture(), "host_session_id", new(ExperienceStartRequest))
	r := evidenceFixture()
	r.CheckReceipt = nil
	check(r, "check_receipt", new(EvidenceRecordRequest))
	for _, r := range []ExperienceReadRequest{{Scope: "global", ID: "id"}, {Scope: "project:A", ID: ""}} {
		if r.Validate() == nil {
			t.Errorf("accepted read %+v", r)
		}
	}
}

package protocol

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"
)

func TestApplicationDesignRecords(t *testing.T) {
	data, err := os.ReadFile("../../docs/intelligence/contracts/examples/application-result.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []map[string]json.RawMessage
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, record := range records {
		kind := string(record["kind"])
		if kind != `"application"` && kind != `"outcome"` {
			continue
		}
		count++
		var id string
		if err := json.Unmarshal(record["id"], &id); err != nil {
			t.Fatal(err)
		}
		input := maps.Clone(record)
		delete(input, "id")
		delete(input, "kind")
		delete(input, "contract_version")
		input["key"] = json.RawMessage(`"saved-key"`)
		b, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		var event any
		if kind == `"application"` {
			var request ApplicationRecordRequest
			if err := DecodeLearningRequest(bytes.NewReader(b), &request); err != nil {
				t.Fatal(err)
			}
			r, err := request.Canonical()
			if err != nil {
				t.Fatal(err)
			}
			event = r.Record(id)
		} else {
			var request OutcomeAssessRequest
			if err := DecodeLearningRequest(bytes.NewReader(b), &request); err != nil {
				t.Fatal(err)
			}
			r, err := request.Canonical()
			if err != nil {
				t.Fatal(err)
			}
			event = r.Record(id)
		}
		got, err := CanonicalLearningJSON(event)
		if err != nil {
			t.Fatal(err)
		}
		want, err := CanonicalLearningJSON(record)
		if err != nil || !bytes.Equal(want, got) {
			t.Fatalf("design record %s: got %s, want %s, err %v", id, got, want, err)
		}
	}
	if count != 2 {
		t.Fatalf("expected one application and one application outcome, found %d records", count)
	}
}

func TestApplicationRequestAdmissionAndReplay(t *testing.T) {
	request := ApplicationRecordRequest{Scope: "project:demo", Key: "save", ApplicationID: "decision", KnowledgeID: "family",
		ExperienceID: "episode", AttemptID: "try", KnowledgeRevision: 2, State: "applied", ContextFingerprint: "target",
		RecordedAt: "2026-11-01T07:00:00.1230-03:00", TransitionReason: "Ran the relocation check."}
	for _, state := range []string{"seen", "applied", "skipped"} {
		r := request
		r.State = state
		got, err := r.Canonical()
		if err != nil || got.RecordedAt != "2026-11-01T10:00:00.123Z" || got.State != state || got.PreviousEventID != nil {
			t.Fatalf("initial %s: %+v, %v", state, got, err)
		}
	}
	r := request
	r.Deviation, r.PreviousEventID = new("Ran on a second clean target"), new("initial-event")
	canonical, err := r.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	event := canonical.Record("next-event")
	if event.ID != "next-event" || event.ApplicationID != "decision" || *event.Deviation != *r.Deviation || *event.PreviousEventID != "initial-event" {
		t.Fatalf("lost transition identity: %+v", event)
	}
	for label, edit := range map[string]func(*ApplicationRecordRequest){
		"global scope":          func(r *ApplicationRecordRequest) { r.Scope = "global" },
		"other knowledge owner": func(r *ApplicationRecordRequest) { r.KnowledgeScope = "project:elsewhere" },
		"key":                   func(r *ApplicationRecordRequest) { r.Key = "" },
		"application ID":        func(r *ApplicationRecordRequest) { r.ApplicationID = " " },
		"attempt ID":            func(r *ApplicationRecordRequest) { r.AttemptID = "" },
		"experience ID":         func(r *ApplicationRecordRequest) { r.ExperienceID = "" },
		"knowledge ID":          func(r *ApplicationRecordRequest) { r.KnowledgeID = "" },
		"revision zero (N02)":   func(r *ApplicationRecordRequest) { r.KnowledgeRevision = 0 },
		"state":                 func(r *ApplicationRecordRequest) { r.State = "helpful" },
		"predecessor":           func(r *ApplicationRecordRequest) { r.PreviousEventID = new("") },
		"context":               func(r *ApplicationRecordRequest) { r.ContextFingerprint = " " },
		"timestamp":             func(r *ApplicationRecordRequest) { r.RecordedAt = "tomorrow" },
		"reason":                func(r *ApplicationRecordRequest) { r.TransitionReason = " " },
		"deviation length":      func(r *ApplicationRecordRequest) { r.Deviation = new(strings.Repeat("é", 4001)) },
		"deviation encoding":    func(r *ApplicationRecordRequest) { r.Deviation = new(string([]byte{0xff})) },
		"escaped payload size": func(r *ApplicationRecordRequest) {
			r.TransitionReason, r.Deviation = strings.Repeat("&", 8000), new(strings.Repeat("&", 4000))
		},
	} {
		r := request
		edit(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("accepted invalid %s", label)
		}
	}
	b, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"previous_event_id", "deviation", "id", "current", "utility", "include_global"} {
		changed := maps.Clone(fields)
		if _, required := changed[key]; required {
			delete(changed, key)
		} else {
			changed[key] = json.RawMessage("true")
		}
		body, err := json.Marshal(changed)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeLearningRequest(bytes.NewReader(body), new(ApplicationRecordRequest)); err == nil {
			t.Errorf("accepted invalid wire field %s", key)
		}
	}
}

func TestApplicationKnowledgeScopeOnWire(t *testing.T) {
	body := []byte(`{"scope":"project:target","key":"use","application_id":"local-use","previous_event_id":null,"experience_id":"episode","attempt_id":"attempt","knowledge_id":"family","knowledge_revision":1,"state":"seen","context_fingerprint":"ctx","deviation":null,"recorded_at":"2026-11-01T10:00:00Z","transition_reason":"Offered the check"}`)
	var old ApplicationRecordRequest
	if err := DecodeLearningRequest(bytes.NewReader(body), &old); err != nil {
		t.Fatal(err)
	}
	expected, err := CanonicalLearningJSON(json.RawMessage(body))
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := CanonicalLearningJSON(old)
	if err != nil || !bytes.Equal(canonical, expected) {
		t.Fatalf("legacy request changed: %s, error=%v", canonical, err)
	}
	for _, field := range []string{`""`, "null", `"global"`, `"project:other"`} {
		wire := bytes.Replace(body, []byte(`"scope":`), []byte(`"knowledge_scope":`+field+`,"scope":`), 1)
		var request ApplicationRecordRequest
		err := DecodeLearningRequest(bytes.NewReader(wire), &request)
		if err == nil {
			err = request.Validate()
		}
		if field != `"global"` {
			if err == nil {
				t.Errorf("accepted knowledge_scope=%s", field)
			}
			continue
		}
		if err != nil || request.Record("event").KnowledgeScope != "global" {
			t.Fatalf("public owner missing from event: %v", err)
		}
	}
}

package protocol

import (
	"strings"
	"testing"
)

func TestApplicationReadSelectorsAndScope(t *testing.T) {
	for _, req := range []ApplicationReadRequest{{Scope: "project:A", EventID: "event"}, {Scope: "project:A", ApplicationID: "decision"}} {
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, req := range []ApplicationReadRequest{{Scope: "global", EventID: "event"}, {Scope: "project:A"},
		{Scope: "project:A", ApplicationID: "app", EventID: "event"}, {Scope: "project:A", EventID: strings.Repeat("a", 257)},
		{Scope: "project:A", ApplicationID: " "}} {
		if err := req.Validate(); err == nil {
			t.Fatalf("accepted invalid lookup: %+v", req)
		}
	}
	var req ApplicationReadRequest
	if err := DecodeLearningRequest(strings.NewReader(`{"scope":"project:A","event_id":"event"}`), &req); err == nil {
		t.Fatal("accepted a missing application_id field")
	}
}

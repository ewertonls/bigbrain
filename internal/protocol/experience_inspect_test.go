package protocol

import (
	"strings"
	"testing"
)

func TestExperienceListCursorWire(t *testing.T) {
	const stamp = "2026-11-30T15:00:00.001Z"
	cursor := ExperienceListCursor("project:A", stamp, "row:a")
	r := ExperienceListRequest{Scope: "project:A", Cursor: cursor, Limit: 100}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	at, id, err := r.Position()
	if err != nil || at != stamp || id != "row:a" {
		t.Fatalf("position %q/%q: %v", at, id, err)
	}
	for _, bad := range []ExperienceListRequest{
		{Scope: "global"}, {Scope: "project:B", Cursor: cursor}, {Scope: r.Scope, Cursor: "!"}, {Scope: r.Scope, Cursor: cursor + "="}, {Scope: r.Scope, Cursor: strings.Repeat("a", 641)}, {Scope: r.Scope, Limit: -1}, {Scope: r.Scope, Limit: 101},
	} {
		if bad.Validate() == nil {
			t.Fatalf("accepted invalid page request %+v", bad)
		}
	}
	var first ExperienceListRequest
	if err := DecodeLearningRequest(strings.NewReader(`{"scope":"project:A"}`), &first); err != nil || first.Validate() != nil {
		t.Fatalf("default page: %+v %v", first, err)
	}
	for _, body := range []string{`{"scope":"project:A","cursor":""}`, `{"scope":"project:A","limit":0}`, `{"scope":"project:A","include_global":true}`} {
		var invalid ExperienceListRequest
		if DecodeLearningRequest(strings.NewReader(body), &invalid) == nil {
			t.Fatalf("accepted malformed wire %s", body)
		}
	}
}

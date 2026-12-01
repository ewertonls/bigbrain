package protocol

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func bundleBytes(t *testing.T, result LearningPrepareResult) []byte {
	t.Helper()
	var body bytes.Buffer
	if err := Encode(&body, result, nil); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

func TestBundleCanonicalMaterial(t *testing.T) {
	req := LearningPrepareRequest{Scope: "project:A", ExperienceID: "ex", Base: &KnowledgeBase{KnowledgeID: "fam", ExpectedRevision: 2}}
	a := json.RawMessage(`{"scope":"project:A","kind":"evidence","id":"ev","text":"<tag>&","nested":{"z":false,"a":9007199254740993}}`)
	b := json.RawMessage(`{"kind":"revision","id":"r","revision":10,"scope":"project:A"}`)
	c := json.RawMessage(`{"kind":"revision","id":"r","revision":2,"scope":"project:A"}`)
	got, err := BuildLearningBundle(req, []json.RawMessage{b, c, a}, false)
	if err != nil {
		t.Fatal(err)
	}
	reordered := json.RawMessage(`{ "id":"ev","scope":"project:A","kind":"evidence","nested":{"a":9007199254740993,"z":false},"text":"\u003ctag\u003e\u0026" }`)
	again, err := BuildLearningBundle(req, []json.RawMessage{reordered, b, c}, false)
	if err != nil || !bytes.Equal(bundleBytes(t, got), bundleBytes(t, again)) || got.Truncated {
		t.Fatalf("unstable bundle: %+v, %+v, %v", got, again, err)
	}
	const canonical = `{"base":{"expected_revision":2,"knowledge_id":"fam"},"experience_id":"ex","records":[{"id":"ev","kind":"evidence","nested":{"a":9007199254740993,"z":false},"scope":"project:A","text":"\u003ctag\u003e\u0026"},{"id":"r","kind":"revision","revision":2,"scope":"project:A"},{"id":"r","kind":"revision","revision":10,"scope":"project:A"}],"scope":"project:A","truncated":false}`
	if want := fmt.Sprintf("%x", sha256.Sum256([]byte(canonical))); got.SourceSnapshot != want {
		t.Fatalf("source snapshot %s, want %s", got.SourceSnapshot, want)
	}
	for _, tc := range []struct {
		name  string
		apply func(*LearningPrepareRequest, []json.RawMessage)
	}{
		{"base", func(r *LearningPrepareRequest, _ []json.RawMessage) {
			r.Base = &KnowledgeBase{KnowledgeID: "fam", ExpectedRevision: 3}
		}},
		{"episode", func(r *LearningPrepareRequest, _ []json.RawMessage) { r.ExperienceID = "ex2" }},
		{"lifecycle", func(_ *LearningPrepareRequest, records []json.RawMessage) {
			records[0] = bytes.Replace(a, []byte(`"text":`), []byte(`"status":"invalidated","text":`), 1)
		}},
		{"scope", func(r *LearningPrepareRequest, records []json.RawMessage) {
			r.Scope = "project:B"
			for i := range records {
				records[i] = bytes.ReplaceAll(records[i], []byte("project:A"), []byte("project:B"))
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := req
			records := []json.RawMessage{a, b, c}
			tc.apply(&next, records)
			changed, err := BuildLearningBundle(next, records, false)
			if err != nil || changed.SourceSnapshot == got.SourceSnapshot {
				t.Fatalf("material change: %+v, %v", changed, err)
			}
		})
	}
	partial, err := BuildLearningBundle(req, []json.RawMessage{a, b, c}, true)
	if err != nil || !partial.Truncated || partial.SourceSnapshot == got.SourceSnapshot {
		t.Fatalf("upstream truncation: %+v, %v", partial, err)
	}
	req.Base.ExpectedRevision++
	if got.Base.ExpectedRevision != 2 {
		t.Fatal("result shares caller's mutable base")
	}
}

func TestBundleExactEnvelopeAndWholeRecordLimit(t *testing.T) {
	req := LearningPrepareRequest{Scope: "project:A", ExperienceID: "id<escaped>"}
	record := func(id, text string) json.RawMessage {
		t.Helper()
		body, err := json.Marshal(map[string]any{"scope": req.Scope, "kind": "evidence", "id": id, "text": text})
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	// Start with escaped text so the filling calculation also covers the
	// emitter's escaping of raw messages, headers and final newline.
	prefix := strings.Repeat("<", 12000)
	probe, err := BuildLearningBundle(req, []json.RawMessage{record("a", prefix)}, false)
	if err != nil {
		t.Fatal(err)
	}
	probeSize := len(bundleBytes(t, probe))
	if probeSize <= MaxLearningBytes || probe.Truncated {
		t.Fatalf("legacy evidence too large for a new write should still fit this read: %d, %v", probeSize, probe.Truncated)
	}
	data := prefix + strings.Repeat("x", MaxLearningResponseBytes-probeSize)
	test := func(records []json.RawMessage, upstream bool, want int, truncated bool) LearningPrepareResult {
		t.Helper()
		result, err := BuildLearningBundle(req, records, upstream)
		if err != nil || len(result.Records) != want || result.Truncated != truncated {
			t.Fatalf("got %d records, truncated=%v, err=%v; want %d, %v", len(result.Records), result.Truncated, err, want, truncated)
		}
		if n := len(bundleBytes(t, result)); n > MaxLearningResponseBytes {
			t.Fatalf("exceeded envelope: %d", n)
		}
		return result
	}
	full := test([]json.RawMessage{record("a", data)}, false, 1, false)
	if n := len(bundleBytes(t, full)); n != MaxLearningResponseBytes {
		t.Fatalf("exact boundary: %d", n)
	}
	test([]json.RawMessage{record("a", data+"x")}, false, 0, true)
	exactTruncated := record("a", data+"x")
	a := test([]json.RawMessage{exactTruncated, record("b", "one")}, false, 1, true)
	b := test([]json.RawMessage{record("b", "different omitted text"), exactTruncated}, false, 1, true)
	if !bytes.Equal(bundleBytes(t, a), bundleBytes(t, b)) || len(bundleBytes(t, a)) != MaxLearningResponseBytes {
		t.Fatal("omitted tail changed bounded material or size")
	}
	// Omit a trailing suffix even if a smaller record after the first overflow would fit.
	test([]json.RawMessage{record("a", "small"), record("b", data), record("c", "small")}, false, 1, true)
}

func TestBundleRejectsInvalidScopeBaseAndTaggedMaterial(t *testing.T) {
	req := LearningPrepareRequest{Scope: "project:A", ExperienceID: "e"}
	for _, r := range []LearningPrepareRequest{
		{Scope: "global", ExperienceID: "e"},
		{Scope: "project:A", ExperienceID: " "},
		{Scope: "project:A", ExperienceID: "e", Base: &KnowledgeBase{KnowledgeID: "x", ExpectedRevision: 0}},
		{Scope: "project:A", ExperienceID: "e", Base: &KnowledgeBase{KnowledgeID: "", ExpectedRevision: 1}},
	} {
		if _, err := BuildLearningBundle(r, nil, false); err == nil {
			t.Fatalf("invalid request accepted: %+v", r)
		}
	}
	for _, bad := range []string{
		`{"scope":"project:B","id":"secret","kind":"evidence"}`,
		`{"scope":"global","id":"global","kind":"evidence"}`,
		`{"id":"x","kind":"evidence"}`,
		`{"scope":"project:A","id":"x"}`,
		`{"scope":"project:A","kind":"evidence","id":"x","revision":0}`,
		`{"scope":"project:A","kind":"evidence","id":"x","id":"y"}`,
		`{"scope":"project:A","kind":"evidence","id":"x"}{}`,
	} {
		if _, err := BuildLearningBundle(req, []json.RawMessage{json.RawMessage(bad)}, false); err == nil {
			t.Errorf("invalid record accepted: %s", bad)
		}
	}
	rec := json.RawMessage(`{"id":"x","kind":"evidence","scope":"project:A"}`)
	if _, err := BuildLearningBundle(req, slices.Repeat([]json.RawMessage{rec}, 2), false); err == nil {
		t.Fatal("duplicate record counted twice")
	}
	for _, data := range []string{
		`{"scope":"project:A","experience_id":"e"}`,
		`{"scope":"project:A","experience_id":"e","base":null,"truncated":false}`,
		`{"scope":"project:A","experience_id":"e","base":null,"source_snapshot":"fabricated"}`,
	} {
		var r LearningPrepareRequest
		if err := DecodeLearningRequest(strings.NewReader(data), &r); err == nil {
			t.Errorf("invalid request shape: %s", data)
		}
	}
}

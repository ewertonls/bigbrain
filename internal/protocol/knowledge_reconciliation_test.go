package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestKnowledgeReconcileWire(t *testing.T) {
	const local = `{"scope":"project:A","key":"review","supporting":{"knowledge_id":"left","revision":9007199254740993},"contrary":{"knowledge_id":"right","revision":2},"outcome":"disputed","text":"Results differ.","author":"Ada","rationale":"Both reports cover the target.","source":"Review notes"}`
	decode := func(body string) (KnowledgeReconcileRequest, error) {
		var r KnowledgeReconcileRequest
		if err := DecodeLearningRequest(strings.NewReader(body), &r); err != nil {
			return r, err
		}
		return r.Canonical()
	}
	with := func(field string) string { return strings.TrimSuffix(local, "}") + "," + field + "}" }
	for _, body := range []string{local, with(`"include_global":false`), with(`"include_global":true`),
		strings.Replace(local, "disputed", "different_contexts", 1),
		strings.Replace(with(`"superseding_side":"supporting"`), "disputed", "supersedes", 1),
		strings.Replace(with(`"superseding_side":"contrary"`), "disputed", "supersedes", 1)} {
		r, err := decode(body)
		if err != nil || r.Validate() != nil || r.Supporting.Revision != 9007199254740993 {
			t.Fatalf("lost saved revision or valid outcome: %+v, %v", r, err)
		}
		canonical, err := CanonicalLearningJSON(r)
		if err != nil || strings.Contains(string(canonical), `"include_global"`) != strings.Contains(body, `"include_global":true`) {
			t.Fatalf("invalid canonical visibility: %s, %v", canonical, err)
		}
	}
	for _, body := range []string{
		strings.Replace(local, `"left"`, `"right"`, 1), strings.Replace(local, "project:A", "global", 1),
		strings.Replace(local, `,"revision":2`, "", 1), strings.Replace(local, `"revision":2`, `"revision":0`, 1),
		strings.Replace(local, `"revision":2`, `"revision":null`, 1), strings.Replace(local, `"revision":2`, `"revision":2.5`, 1),
		strings.Replace(local, `"knowledge_id":"right"`, `"knowledge_id":"right","knowledge_id":"other"`, 1),
		strings.Replace(local, `"knowledge_id":"right"`, `"knowledge_id":"right","source":"other"`, 1),
		strings.Replace(local, `"text":"Results differ."`, `"text":" "`, 1), strings.Replace(local, `"author":"Ada"`, `"author":null`, 1),
		strings.Replace(local, "Results differ.", strings.Repeat("界", 8001), 1),
		strings.Replace(strings.Replace(local, "Results differ.", strings.Repeat("&", 8000), 1), "Ada", strings.Repeat("<", 4096), 1),
		strings.Replace(local, "Review notes", strings.Repeat("界", 1366), 1),
		strings.Replace(local, "disputed", "supersedes", 1), strings.Replace(local, "disputed", "unsupported", 1),
		strings.Replace(with(`"superseding_side":"left"`), "disputed", "supersedes", 1),
		with(`"superseding_side":"supporting"`), with(`"superseding_side":null`), with(`"include_global":null`), with(`"include_global":"true"`),
		with(`"applies_when":"different"`), with(`"policy_version":"grant"`),
	} {
		if _, err := decode(body); err == nil {
			t.Errorf("accepted invalid revision review %s", body)
		}
	}
}

func TestAdviceConflictPreservesOrdinalAndWholePair(t *testing.T) {
	r, item := adviceFixture(), reviewedAdvice()
	item.Disposition = "withheld"
	item.Reasons = []string{"CONFLICT_UNRESOLVED"}
	item.Conflicts = []AdviceConflict{{ReviewID: "review", SupportingID: "left", ContraryID: "right"}}
	packet := func() TaskAdviceResult {
		t.Helper()
		result, err := BuildTaskAdvice(r, []AdviceItem{item}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	legacy := packet()
	body, err := json.Marshal(item.Conflicts[0])
	if err != nil || string(body) != `{"review_id":"review","supporting_id":"left","contrary_id":"right"}` ||
		!strings.Contains(legacy.Content, `Review "review": supporting "left", contrary "right"`) {
		t.Fatalf("legacy pair changed: %s, %+v, %v", body, legacy, err)
	}
	item.Conflicts[0].SupportingRevision = 2
	if _, err := BuildTaskAdvice(r, []AdviceItem{item}, nil); err == nil {
		t.Fatal("accepted a conflict with a missing ordinal")
	}
	item.Conflicts[0].ContraryRevision = 3
	full := packet()
	if !strings.Contains(full.Content, `Review "review": supporting "left" rev 2, contrary "right" rev 3`) || full.ContextFingerprint == legacy.ContextFingerprint {
		t.Fatalf("missing revision identity: %+v", full)
	}
	item.Conflicts[0].SupportingRevision = 4
	if packet().ContextFingerprint == full.ContextFingerprint {
		t.Fatal("new exact revision shared the former pair's fingerprint")
	}
	r.MaxContentBytes = full.ContentBytes - 1
	short := packet()
	if len(short.Items) != 0 || short.OmittedItems != 1 || strings.Contains(short.Content, "left") || strings.Contains(short.Content, "right") {
		t.Fatalf("a partial revision pair reached advice: %+v", short)
	}
}

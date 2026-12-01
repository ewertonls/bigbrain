package protocol

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestProcedureBriefingIsAnIndivisibleUnit(t *testing.T) {
	body, err := os.ReadFile("../../docs/intelligence/contracts/examples/procedure.json")
	if err != nil {
		t.Fatal(err)
	}
	var procedure Procedure
	if err := json.Unmarshal(body, &procedure); err != nil {
		t.Fatal(err)
	}
	item := reviewedAdvice()
	inputs := ProcedureBindings{"artifact": "bin/tool", "line_count": int64(1)}
	item.KnowledgeKind, item.Procedure, item.ProcedureParameters = "procedure", &procedure, &inputs
	req := adviceFixture()
	full, err := BuildTaskAdvice(req, []AdviceItem{item}, nil)
	if err != nil || len(full.Items) != 1 || !strings.Contains(full.Content, procedure.Steps[1].OnFailure) {
		t.Fatalf("complete procedure: %+v, %v", full, err)
	}
	req.MaxContentBytes = len(full.Content) - 1
	short, err := BuildTaskAdvice(req, []AdviceItem{item}, nil)
	if err != nil || len(short.Items) != 0 || short.OmittedItems != 1 || strings.Contains(short.Content, "Step 1") {
		t.Fatalf("partial procedure under a tight budget: %+v, %v", short, err)
	}
	req.MaxContentBytes = MaxAdviceContentBytes
	for _, disposition := range []string{"conditional", "withheld"} {
		item.Disposition = disposition
		packet, err := BuildTaskAdvice(req, []AdviceItem{item}, nil)
		if err != nil || len(packet.Items) != 1 || packet.Items[0].Procedure != nil || packet.Items[0].ProcedureParameters != nil ||
			strings.Contains(packet.Content, "bin/tool") || strings.Contains(packet.Content, procedure.Steps[0].Action) {
			t.Fatalf("exposed suppressed procedure: %+v, %v", packet, err)
		}
	}
	item.Disposition = "recommended"
	for _, bad := range []ProcedureBindings{{"artifact": "bin/tool"}, {"artifact": "bin/tool", "line_count": true}, {"artifact": "bin/tool", "line_count": int64(1), "unrelated": "private-input"}} {
		item.ProcedureParameters = &bad
		if _, err := BuildTaskAdvice(req, []AdviceItem{item}, nil); err == nil {
			t.Fatalf("rendered inconsistent bindings: %+v", bad)
		}
	}
}

package protocol

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestSkillDraftRequestRequiresExactOwnerAndTask(t *testing.T) {
	inputs := ProcedureBindings{}
	request := SkillDraftRequest{Scope: "project:target", Visibility: "local", KnowledgeID: "procedure", Revision: 1,
		Task: ProcedureAdviceRequest{TaskAdviceRequest: adviceFixture(), ProcedureParameters: &inputs}}
	if err := request.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*SkillDraftRequest){
		"scope differs":        func(r *SkillDraftRequest) { r.Scope = "project:other" },
		"unknown owner":        func(r *SkillDraftRequest) { r.Visibility = "either" },
		"public opt-in":        func(r *SkillDraftRequest) { r.Visibility = "portable" },
		"exact ordinal":        func(r *SkillDraftRequest) { r.Revision = 0 },
		"missing ID":           func(r *SkillDraftRequest) { r.KnowledgeID = "" },
		"missing input object": func(r *SkillDraftRequest) { r.Task.ProcedureParameters = nil },
	} {
		bad := request
		mutate(&bad)
		if bad.Validate() == nil {
			t.Errorf("accepted %s", name)
		}
	}
	request.Visibility, request.Task.IncludeGlobal = "portable", true
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var got SkillDraftRequest
	if err := DecodeLearningRequest(bytes.NewReader(data), &got); err != nil || got.Validate() != nil {
		t.Fatalf("portable request: %+v %v", got, err)
	}
}

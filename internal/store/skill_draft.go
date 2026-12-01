package store

import (
	"errors"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) PrepareSkillDraft(r protocol.SkillDraftRequest) (protocol.SkillDraftResult, error) {
	var result protocol.SkillDraftResult
	if err := r.Validate(); err != nil {
		return result, err
	}
	owner := r.Scope
	if r.Visibility == "portable" {
		owner = "global"
	}
	// Reading the current head in exactly one namespace also verifies the
	// grant, projection and material support appropriate to that owner.
	k, err := s.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: owner, KnowledgeID: r.KnowledgeID})
	if err != nil {
		var failure *protocol.Error
		if errors.As(err, &failure) && failure.Code == "NOT_FOUND" {
			return withheldDraft("PROCEDURE_UNAVAILABLE"), nil
		}
		return result, err
	}
	v := k.Revision
	if v.Revision != r.Revision || v.Lifecycle != "qualified" {
		return withheldDraft("REVISION_NOT_CURRENT"), nil
	}
	if v.KnowledgeKind != "procedure" || v.Procedure == nil || k.Review == nil || v.ValidateAdviceContent() != nil {
		return withheldDraft("LEGACY_UNQUALIFIED"), nil
	}
	if k.SupportStatus != "current" {
		return withheldDraft("EVIDENCE_STALE"), nil
	}
	var item protocol.AdviceItem
	if _, err := s.gateAdvice(r.Task.TaskAdviceRequest, k, &item, adviceConflictLimit); err != nil {
		return result, err
	}
	if item.Disposition != "withheld" {
		gateProcedure(v.Procedure, r.Task.ProcedureParameters, &item)
	}
	result = protocol.SkillDraftResult{Disposition: item.Disposition, Reasons: item.Reasons, MissingFields: item.MissingFields}
	if item.Disposition != "recommended" {
		return result, nil
	}
	summary, err := s.revisionApplicationResults(r.Scope, owner, r.KnowledgeID, r.Revision)
	if err != nil {
		return protocol.SkillDraftResult{}, err
	}
	result.Revision, result.Results = &v, summary
	return result, nil
}

func withheldDraft(reason string) protocol.SkillDraftResult {
	return protocol.SkillDraftResult{Disposition: "withheld", Reasons: []string{reason}}
}

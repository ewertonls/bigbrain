package protocol

// Scope identifies the consuming project. Visibility selects the exact owner of
// the procedure, so a same-named local family cannot replace a public one.
type SkillDraftRequest struct {
	Scope       string                 `json:"scope"`
	Visibility  string                 `json:"visibility"`
	KnowledgeID string                 `json:"knowledge_id"`
	Revision    int64                  `json:"revision"`
	Task        ProcedureAdviceRequest `json:"task"`
}

func (r SkillDraftRequest) Validate() error {
	if err := validateProjectScope(r.Scope); err != nil {
		return err
	}
	if r.Task.Scope != r.Scope {
		return NewError("INVALID_SCOPE", "The task and skill draft must select the same target project.")
	}
	switch r.Visibility {
	case "local":
	case "portable":
		if !r.Task.IncludeGlobal {
			return NewError("INVALID_SCOPE", "Portable drafts require explicit global inclusion in the task.")
		}
	default:
		return NewError("INVALID_REQUEST", "Select local or portable visibility for the skill draft.")
	}
	if !validText(r.KnowledgeID, 256) || r.Revision < 1 {
		return NewError("INVALID_REQUEST", "Supply a knowledge family ID and positive exact revision for the skill draft.")
	}
	if err := r.Task.Validate(); err != nil {
		return err
	}
	_, err := CanonicalLearningJSON(r)
	return err
}

type SkillDraftResult struct {
	Disposition   string             `json:"disposition"`
	Reasons       []string           `json:"reasons"`
	MissingFields []string           `json:"missing_fields,omitempty"`
	Revision      *KnowledgeRevision `json:"revision,omitempty"`
	Results       *TransferResults   `json:"results,omitempty"`
}

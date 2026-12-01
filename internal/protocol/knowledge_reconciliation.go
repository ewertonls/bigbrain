package protocol

type ReconciliationRevision struct {
	KnowledgeID string `json:"knowledge_id"`
	Revision    int64  `json:"revision"`
}

type KnowledgeReconcileRequest struct {
	Scope           string                 `json:"scope"`
	Key             string                 `json:"key"`
	Supporting      ReconciliationRevision `json:"supporting"`
	Contrary        ReconciliationRevision `json:"contrary"`
	Outcome         string                 `json:"outcome"`
	SupersedingSide string                 `json:"superseding_side,omitempty"`
	Text            string                 `json:"text"`
	Author          string                 `json:"author"`
	Rationale       string                 `json:"rationale"`
	Source          string                 `json:"source"`
	IncludeGlobal   bool                   `json:"include_global,omitempty"`
}

func (r KnowledgeReconcileRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r KnowledgeReconcileRequest) Canonical() (KnowledgeReconcileRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.Key, 256) || !validText(r.Supporting.KnowledgeID, 256) || !validText(r.Contrary.KnowledgeID, 256) ||
		r.Supporting.KnowledgeID == r.Contrary.KnowledgeID || r.Supporting.Revision < 1 || r.Contrary.Revision < 1 {
		return r, NewError("INVALID_REQUEST", "Supply a key and a positive revision for each of two distinct knowledge families.")
	}
	if !validLearningText(r.Text) || !validText(r.Author, maxSourceBytes) || !validText(r.Rationale, maxSourceBytes) || !validText(r.Source, maxSourceBytes) {
		return r, NewError("INVALID_REQUEST", "Supply a bounded review conclusion, author, rationale and source.")
	}
	if err := validateReconciliationOutcome(r.Outcome, r.SupersedingSide); err != nil {
		return r, err
	}
	_, err := CanonicalLearningJSON(r)
	return r, err
}

func validateReconciliationOutcome(outcome, supersedingSide string) error {
	switch outcome {
	case "different_contexts", "disputed":
		if supersedingSide != "" {
			return NewError("INVALID_REQUEST", "A superseding side applies only to the supersedes outcome.")
		}
	case "supersedes":
		if supersedingSide != "supporting" && supersedingSide != "contrary" {
			return NewError("INVALID_REQUEST", "Choose supporting or contrary as the superseding side.")
		}
	default:
		return NewError("INVALID_REQUEST", "Choose different_contexts, disputed, or supersedes as the outcome.")
	}
	return nil
}

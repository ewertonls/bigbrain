package protocol

import "regexp"

// KnowledgeProposal is the producer's contribution. The request supplies the
// episode and retry key, while the stored record carries a server-issued ID.
type KnowledgeProposal struct {
	Scope                 string         `json:"scope"`
	KnowledgeKind         string         `json:"knowledge_kind"`
	Procedure             *Procedure     `json:"procedure,omitempty"`
	Statement             string         `json:"statement"`
	AppliesWhen           Condition      `json:"applies_when"`
	ExcludedWhen          []Condition    `json:"excluded_when"`
	VerificationRecipe    []string       `json:"verification_recipe"`
	SupportingEvidenceIDs []string       `json:"supporting_evidence_ids"`
	ContraryEvidenceIDs   []string       `json:"contrary_evidence_ids"`
	Rationale             string         `json:"rationale"`
	Limitations           []string       `json:"limitations"`
	Producer              Producer       `json:"producer"`
	SourceSnapshot        string         `json:"source_snapshot"`
	Base                  *KnowledgeBase `json:"base"`
}

type LearningSubmitRequest struct {
	Key          string `json:"key"`
	ExperienceID string `json:"experience_id"`
	KnowledgeProposal
}

type KnowledgeProposalRecord struct {
	ContractVersion int    `json:"contract_version"`
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	KnowledgeProposal
}

var snapshotDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (r LearningSubmitRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r LearningSubmitRequest) Canonical() (LearningSubmitRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.Key, 256) || !validText(r.ExperienceID, 256) || !snapshotDigest.MatchString(r.SourceSnapshot) {
		return r, NewError("INVALID_REQUEST", "Supply a key, experience ID and the SHA-256 source snapshot returned by prepare.")
	}
	if r.Base != nil {
		if err := r.Base.Validate(); err != nil {
			return r, err
		}
	}
	switch r.KnowledgeKind {
	case "procedure":
		if r.Procedure == nil {
			return r, NewError("INVALID_REQUEST", "A procedure candidate requires a structured procedure body.")
		}
		if err := r.Procedure.ValidateGuidance(r.Statement, r.VerificationRecipe); err != nil {
			return r, err
		}
	case "lesson", "warning":
		if r.Procedure != nil {
			return r, NewError("INVALID_REQUEST", "Only a procedure candidate can declare a procedure body.")
		}
	default:
		return r, NewError("INVALID_REQUEST", "A structured candidate must be a lesson, warning or procedure.")
	}
	if !validLearningText(r.Statement) || !validLearningText(r.Rationale) {
		return r, NewError("INVALID_REQUEST", "Supply a bounded statement and its observable rationale.")
	}
	if !validProposalTexts(r.VerificationRecipe) || !validProposalTexts(r.Limitations) {
		return r, NewError("INVALID_REQUEST", "Supply 1 to 12 verification steps and 1 to 12 limitations with nonblank text.")
	}
	if err := ValidateConditions(r.AppliesWhen, r.ExcludedWhen); err != nil {
		return r, err
	}
	if err := r.Producer.Validate(); err != nil {
		return r, err
	}
	if len(r.SupportingEvidenceIDs) == 0 {
		return r, NewError("INVALID_REQUEST", "A candidate requires at least one supporting evidence ID from its bundle.")
	}
	var err error
	r.SupportingEvidenceIDs, err = canonicalEvidenceIDs(r.SupportingEvidenceIDs)
	if err != nil {
		return r, err
	}
	r.ContraryEvidenceIDs, err = canonicalEvidenceIDs(r.ContraryEvidenceIDs)
	if err != nil {
		return r, err
	}
	_, err = CanonicalLearningJSON(r)
	return r, err
}

func validProposalTexts(items []string) bool {
	if len(items) == 0 || len(items) > 12 {
		return false
	}
	for _, text := range items {
		if !validLearningText(text) {
			return false
		}
	}
	return true
}

func (r LearningSubmitRequest) Record(id string) KnowledgeProposalRecord {
	return KnowledgeProposalRecord{ContractVersion: 1, Kind: "knowledge_proposal", ID: id, KnowledgeProposal: r.KnowledgeProposal}
}

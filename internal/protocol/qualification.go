package protocol

import "encoding/json"

// ReviewAttribution is the portion of a review that can be included in an
// approved revision. Authorization comes from the daemon's scoped policy.
type ReviewAttribution struct {
	Reviewer      string `json:"reviewer"`
	PolicyVersion string `json:"policy_version"`
	ReviewedAt    string `json:"reviewed_at"`
}

func (a ReviewAttribution) Canonical() (ReviewAttribution, error) {
	if !validText(a.Reviewer, 256) || !validText(a.PolicyVersion, 256) {
		return a, NewError("INVALID_REQUEST", "Supply the reviewer and the review policy version.")
	}
	var err error
	a.ReviewedAt, err = canonicalTimestamp(a.ReviewedAt)
	return a, err
}

type KnowledgeQualifyRequest struct {
	Scope            string  `json:"scope"`
	Key              string  `json:"key"`
	ProposalID       string  `json:"proposal_id"`
	SourceSnapshot   string  `json:"source_snapshot"`
	ExpectedReviewID *string `json:"expected_review_id"`
	Decision         string  `json:"decision"`
	Rationale        string  `json:"rationale"`
	ReviewAttribution
}

func (r KnowledgeQualifyRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r KnowledgeQualifyRequest) Canonical() (KnowledgeQualifyRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.Key, 256) || !validText(r.ProposalID, 256) || !snapshotDigest.MatchString(r.SourceSnapshot) ||
		r.ExpectedReviewID != nil && !validText(*r.ExpectedReviewID, 256) {
		return r, NewError("INVALID_REQUEST", "Supply a key, proposal ID, source snapshot and expected review ID or null.")
	}
	switch r.Decision {
	case "accept", "reject", "narrow", "dispute":
	default:
		return r, NewError("INVALID_REQUEST", "Choose accept, reject, narrow or dispute for the review decision.")
	}
	if !validLearningText(r.Rationale) {
		return r, NewError("INVALID_REQUEST", "Supply a nonblank rationale for the review decision.")
	}
	var err error
	r.ReviewAttribution, err = r.ReviewAttribution.Canonical()
	if err != nil {
		return r, err
	}
	_, err = CanonicalLearningJSON(r)
	return r, err
}

// QualificationReview includes the grant in effect when the decision was
// recorded. These policy fields never enter the client's write request.
type QualificationReview struct {
	ID               string   `json:"id"`
	Scope            string   `json:"scope"`
	ProposalID       string   `json:"proposal_id"`
	Decision         string   `json:"decision"`
	Rationale        string   `json:"rationale"`
	SourceSnapshot   string   `json:"source_snapshot"`
	ExpectedReviewID *string  `json:"expected_review_id"`
	ReviewerOrigin   string   `json:"reviewer_origin"`
	AllowedScope     string   `json:"allowed_scope"`
	AllowedKinds     []string `json:"allowed_kinds"`
	ReviewAttribution
}

type KnowledgeRevision struct {
	ContractVersion    int               `json:"contract_version"`
	Kind               string            `json:"kind"`
	KnowledgeID        string            `json:"knowledge_id"`
	Revision           int64             `json:"revision"`
	Scope              string            `json:"scope"`
	KnowledgeKind      string            `json:"knowledge_kind"`
	Procedure          *Procedure        `json:"procedure,omitempty"`
	Lifecycle          string            `json:"lifecycle"`
	Statement          string            `json:"statement"`
	AppliesWhen        Condition         `json:"applies_when"`
	ExcludedWhen       []Condition       `json:"excluded_when"`
	VerificationRecipe []string          `json:"verification_recipe"`
	ApprovedSource     string            `json:"approved_source"`
	Review             ReviewAttribution `json:"review"`
	RevertRevision     *int64            `json:"revert_revision,omitempty"`
}

type KnowledgeReadRequest struct {
	Scope         string `json:"scope"`
	KnowledgeID   string `json:"knowledge_id"`
	Revision      *int64 `json:"revision"`
	IncludeGlobal bool   `json:"include_global"`
}

func (r KnowledgeReadRequest) Validate() error {
	if err := validateReadScope(r.Scope, r.IncludeGlobal); err != nil {
		return err
	}
	if !validText(r.KnowledgeID, 256) || r.Revision != nil && *r.Revision < 1 {
		return NewError("INVALID_REQUEST", "Supply a knowledge ID and a positive revision or null for the current head.")
	}
	return nil
}

type KnowledgeReadResult struct {
	Revision      KnowledgeRevision `json:"revision"`
	Review        json.RawMessage   `json:"review"`
	SupportStatus string            `json:"support_status"`
}

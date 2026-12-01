package protocol

// These are exactly the fields a reviewer can approve for global publication.
// Ownership, provenance and computed statistics stay outside this projection.
type PublicKnowledgeFields struct {
	KnowledgeKind      string            `json:"knowledge_kind"`
	Procedure          *Procedure        `json:"procedure,omitempty"`
	Statement          string            `json:"statement"`
	AppliesWhen        Condition         `json:"applies_when"`
	ExcludedWhen       []Condition       `json:"excluded_when"`
	VerificationRecipe []string          `json:"verification_recipe"`
	ApprovedSource     string            `json:"approved_source"`
	Review             ReviewAttribution `json:"review"`
}

func (f PublicKnowledgeFields) Canonical() (PublicKnowledgeFields, error) {
	if !validStructuredAdvice(f.KnowledgeKind, f.Statement, f.ApprovedSource, f.VerificationRecipe, f.Procedure) {
		return f, NewError("INVALID_REQUEST", "Supply a complete public projection with its statement, source and verification recipe.")
	}
	if err := ValidateConditions(f.AppliesWhen, f.ExcludedWhen); err != nil {
		return f, err
	}
	var err error
	f.Review, err = f.Review.Canonical()
	if err != nil {
		return f, err
	}
	_, err = CanonicalLearningJSON(f)
	return f, err
}

type KnowledgePublicationPreviewRequest struct {
	Scope            string                `json:"scope"`
	KnowledgeID      string                `json:"knowledge_id"`
	ExpectedRevision int64                 `json:"expected_revision"`
	PublicFields     PublicKnowledgeFields `json:"public_fields"`
}

func (r KnowledgePublicationPreviewRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r KnowledgePublicationPreviewRequest) Canonical() (KnowledgePublicationPreviewRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.KnowledgeID, 256) || r.ExpectedRevision < 1 {
		return r, NewError("INVALID_REQUEST", "Supply the origin knowledge family ID and its positive expected revision.")
	}
	var err error
	r.PublicFields, err = r.PublicFields.Canonical()
	if err != nil {
		return r, err
	}
	_, err = CanonicalLearningJSON(r)
	return r, err
}

type KnowledgePublicationPreviewResult struct {
	KnowledgeID      string                `json:"knowledge_id"`
	ExpectedRevision int64                 `json:"expected_revision"`
	SourceSnapshot   string                `json:"source_snapshot"`
	PublicFields     PublicKnowledgeFields `json:"public_fields"`
}

type KnowledgePublishRequest struct {
	Scope            string                `json:"scope"`
	Key              string                `json:"key"`
	KnowledgeID      string                `json:"knowledge_id"`
	ExpectedRevision int64                 `json:"expected_revision"`
	SourceSnapshot   string                `json:"source_snapshot"`
	PublicFields     PublicKnowledgeFields `json:"public_fields"`
}

func (r KnowledgePublishRequest) PreviewRequest() KnowledgePublicationPreviewRequest {
	return KnowledgePublicationPreviewRequest{
		Scope: r.Scope, KnowledgeID: r.KnowledgeID, ExpectedRevision: r.ExpectedRevision, PublicFields: r.PublicFields,
	}
}

func (r KnowledgePublishRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r KnowledgePublishRequest) Canonical() (KnowledgePublishRequest, error) {
	if !validText(r.Key, 256) || !snapshotDigest.MatchString(r.SourceSnapshot) {
		return r, NewError("INVALID_REQUEST", "Supply a key and the SHA-256 source snapshot returned by the reviewed publication preview.")
	}
	preview, err := r.PreviewRequest().Canonical()
	if err != nil {
		return r, err
	}
	r.PublicFields = preview.PublicFields
	_, err = CanonicalLearningJSON(r)
	return r, err
}

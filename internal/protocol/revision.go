package protocol

type KnowledgeRestorePrepareRequest struct {
	Scope            string `json:"scope"`
	KnowledgeID      string `json:"knowledge_id"`
	ExpectedRevision int64  `json:"expected_revision"`
	RevertRevision   int64  `json:"revert_revision"`
}

func (r KnowledgeRestorePrepareRequest) Validate() error {
	if err := validateProjectScope(r.Scope); err != nil {
		return err
	}
	if !validText(r.KnowledgeID, 256) || r.RevertRevision < 1 || r.RevertRevision >= r.ExpectedRevision {
		return NewError("INVALID_REQUEST", "Supply a knowledge family ID and a positive revision earlier than the expected current revision.")
	}
	return nil
}

type KnowledgeReviseRequest struct {
	Scope            string            `json:"scope"`
	Key              string            `json:"key"`
	KnowledgeID      string            `json:"knowledge_id"`
	ExpectedRevision int64             `json:"expected_revision"`
	ProposalID       *string           `json:"proposal_id"`
	SourceSnapshot   string            `json:"source_snapshot"`
	Review           ReviewAttribution `json:"review"`
	RevertRevision   *int64            `json:"revert_revision"`
}

func (r KnowledgeReviseRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r KnowledgeReviseRequest) Canonical() (KnowledgeReviseRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.Key, 256) || !validText(r.KnowledgeID, 256) || r.ExpectedRevision < 1 || !snapshotDigest.MatchString(r.SourceSnapshot) {
		return r, NewError("INVALID_REQUEST", "Supply a key, knowledge family ID, positive expected revision and SHA-256 source snapshot.")
	}
	if (r.ProposalID == nil) == (r.RevertRevision == nil) {
		return r, NewError("INVALID_REQUEST", "Supply either a proposal ID or an earlier revision to restore. Set the other field to null.")
	}
	if r.ProposalID != nil && !validText(*r.ProposalID, 256) {
		return r, NewError("INVALID_REQUEST", "Supply a valid proposal ID.")
	}
	if r.RevertRevision != nil && (*r.RevertRevision < 1 || *r.RevertRevision >= r.ExpectedRevision) {
		return r, NewError("INVALID_REQUEST", "Restore a positive revision earlier than the expected current revision.")
	}
	var err error
	r.Review, err = r.Review.Canonical()
	if err != nil {
		return r, err
	}
	_, err = CanonicalLearningJSON(r)
	return r, err
}

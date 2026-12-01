package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

type reviewCandidateInput struct {
	Scope      string `json:"scope"`
	ProposalID string `json:"proposal_id"`
}

func (q reviewCandidateInput) Validate() error {
	return (protocol.ExperienceReadRequest{Scope: q.Scope, ID: q.ProposalID}).Validate()
}

type reviewCandidateResult struct {
	Candidate        *protocol.CandidateHistory    `json:"candidate"`
	ExpectedReviewID *string                       `json:"expected_review_id"`
	Base             *protocol.KnowledgeReadResult `json:"base,omitempty"`
	Current          *protocol.KnowledgeReadResult `json:"current,omitempty"`
	BaseStatus       string                        `json:"base_status"`
	BaseEvidence     *reviewEvidenceRefs           `json:"base_evidence,omitempty"`
	EvidenceStatus   map[string]string             `json:"evidence_status"`
	// A JS client can display exact native values and retain ordinals for a
	// later write even after its transport has parsed JSON numbers as doubles.
	CandidateJSON        string `json:"candidate_json"`
	BaseJSON             string `json:"base_json,omitempty"`
	CurrentJSON          string `json:"current_json,omitempty"`
	ExpectedRevisionText string `json:"expected_revision_text,omitempty"`
	CurrentRevisionText  string `json:"current_revision_text,omitempty"`
}

type reviewEvidenceRefs struct {
	SupportingEvidenceIDs []string `json:"supporting_evidence_ids"`
	ContraryEvidenceIDs   []string `json:"contrary_evidence_ids"`
	RequiredSupportCount  int64    `json:"required_support_count"`
	RequiredContraryCount int64    `json:"required_contrary_count"`
}

type reviewCandidateRead func(string, interface{ Validate() error }) (json.RawMessage, error)

func (v *viewer) reviewCandidate(ctx context.Context, q reviewCandidateInput) (reviewCandidateResult, error) {
	if err := v.learningScope(q.Scope, false); err != nil {
		return reviewCandidateResult{}, err
	}
	if err := q.Validate(); err != nil {
		return reviewCandidateResult{}, err
	}
	client, err := v.reviewClient(ctx, "")
	if err != nil {
		return reviewCandidateResult{}, err
	}
	return inspectReviewCandidate(q, func(op string, req interface{ Validate() error }) (json.RawMessage, error) {
		if err := req.Validate(); err != nil {
			return nil, err
		}
		if op == "knowledge-read-v1" && client.SupportsLearning("knowledge-read-structured-v1") {
			op = "knowledge-read-structured-v1"
		}
		var raw json.RawMessage
		err := client.Call(ctx, op, req, &raw)
		return raw, err
	})
}

func inspectReviewCandidate(q reviewCandidateInput, read reviewCandidateRead) (reviewCandidateResult, error) {
	var result reviewCandidateResult
	status := make(map[string]string)
	candidate, raw, err := readReviewProposal(q, read, status)
	if err != nil {
		return result, err
	}
	result = reviewCandidateResult{Candidate: candidate, CandidateJSON: raw, BaseStatus: "none", EvidenceStatus: status}
	if n := len(candidate.Reviews); n > 0 {
		result.ExpectedReviewID = &candidate.Reviews[n-1].ID
	}
	if candidate.Base == nil {
		return result, nil
	}

	// Read the retained base by ordinal. A second read of the current head
	// can explain an intervening edit, but never replaces the frozen selection.
	base := candidate.Base
	result.ExpectedRevisionText = strconv.FormatInt(base.ExpectedRevision, 10)
	req := protocol.KnowledgeReadRequest{Scope: q.Scope, KnowledgeID: base.KnowledgeID, Revision: &base.ExpectedRevision}
	old, oldJSON, sourceID, err := readReviewRevision(req, read)
	if err != nil {
		return reviewCandidateResult{}, err
	}
	result.BaseStatus = "unavailable"
	if old != nil {
		result.Base, result.BaseJSON, result.BaseStatus = old, oldJSON, "available"
	}
	if sourceID != "" {
		source, _, err := readReviewProposal(reviewCandidateInput{Scope: q.Scope, ProposalID: sourceID}, read, status)
		if err != nil && !reviewRefMissing(err) {
			return reviewCandidateResult{}, err
		}
		if source != nil {
			result.BaseEvidence = &reviewEvidenceRefs{
				SupportingEvidenceIDs: source.SupportingEvidenceIDs, ContraryEvidenceIDs: source.ContraryEvidenceIDs,
				RequiredSupportCount: source.RequiredSupportCount, RequiredContraryCount: source.RequiredContraryCount,
			}
		}
	}
	req.Revision = nil
	head, headJSON, _, err := readReviewRevision(req, read)
	if err != nil {
		return reviewCandidateResult{}, err
	}
	if head != nil && head.Revision.Revision > base.ExpectedRevision {
		result.Current, result.CurrentJSON = head, headJSON
		result.CurrentRevisionText = strconv.FormatInt(head.Revision.Revision, 10)
	}
	return result, nil
}

func readReviewProposal(q reviewCandidateInput, read reviewCandidateRead, status map[string]string) (*protocol.CandidateHistory, string, error) {
	raw, err := read("history", protocol.HistoryRequest{Scope: q.Scope, ID: q.ProposalID, Limit: protocol.MaxQueryLimit})
	if err != nil {
		return nil, "", err
	}
	var history protocol.HistoryResult
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&history) != nil || history.Memory.ID != q.ProposalID || history.Memory.Scope != q.Scope {
		return nil, "", protocol.NewError("INVALID_RESPONSE", "The returned history does not match the selected proposal and project.")
	}
	c := history.Candidate
	if history.Memory.Type != "lesson_proposal" || c == nil {
		return nil, "", protocol.NewError("NOT_FOUND", "No structured candidate was found in the selected project.")
	}
	if c.ID != q.ProposalID || c.Scope != q.Scope || c.Kind != "knowledge_proposal" || c.ContractVersion != 1 ||
		(c.Base != nil && c.Base.Validate() != nil) || (c.ReviewsTruncated && len(c.Reviews) == 0) {
		return nil, "", protocol.NewError("INVALID_RESPONSE", "The candidate identity or recorded base is invalid.")
	}
	for _, r := range c.Reviews {
		if r.Scope != q.Scope || r.ProposalID != c.ID || r.ID == "" {
			return nil, "", protocol.NewError("INVALID_RESPONSE", "A review does not belong to the selected candidate.")
		}
	}
	for _, side := range [][]string{c.SupportingEvidenceIDs, c.ContraryEvidenceIDs} {
		for _, id := range side {
			if _, exists := status[id]; !exists {
				status[id] = "uninspected"
			}
		}
	}
	for _, ref := range history.Related {
		if _, cited := status[ref.ID]; cited && ref.Scope == q.Scope && ref.Path.Scope == q.Scope &&
			ref.Path.Direction == "forward" && (ref.Path.Kind == "derived_from" || ref.Path.Kind == "contrary_evidence") &&
			(ref.Status == "active" || ref.Status == "invalidated") {
			status[ref.ID] = ref.Status
		}
	}
	data, err := json.Marshal(c)
	return c, string(data), err
}

func readReviewRevision(req protocol.KnowledgeReadRequest, read reviewCandidateRead) (*protocol.KnowledgeReadResult, string, string, error) {
	raw, err := read("knowledge-read-v1", req)
	if reviewRefMissing(err) {
		return nil, "", "", nil
	}
	if err != nil {
		return nil, "", "", err
	}
	var k protocol.KnowledgeReadResult
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&k) != nil || k.Revision.Scope != req.Scope || k.Revision.KnowledgeID != req.KnowledgeID ||
		k.Revision.Revision < 1 || req.Revision != nil && k.Revision.Revision != *req.Revision {
		return nil, "", "", protocol.NewError("INVALID_RESPONSE", "The returned knowledge does not match the selected revision and project.")
	}
	var review *protocol.QualificationReview
	if len(k.Review) > 0 && (json.Unmarshal(k.Review, &review) != nil || review != nil &&
		(review.Scope != req.Scope || review.ID == "" || review.Decision != "accept")) {
		return nil, "", "", protocol.NewError("INVALID_RESPONSE", "The revision has an invalid project approval.")
	}
	var sourceID string
	if review != nil {
		sourceID = review.ProposalID
	}
	return &k, string(raw), sourceID, nil
}

func reviewRefMissing(err error) bool {
	var pe *protocol.Error
	return errors.As(err, &pe) && pe.Code == "NOT_FOUND"
}

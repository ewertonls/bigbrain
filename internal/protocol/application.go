package protocol

import (
	"strings"
	"unicode/utf8"
)

// ApplicationID identifies one decision to use an exact revision. The store
// assigns a separate event ID to each accepted transition.
type ApplicationRecordRequest struct {
	Scope              string  `json:"scope"`
	Key                string  `json:"key"`
	ApplicationID      string  `json:"application_id"`
	PreviousEventID    *string `json:"previous_event_id"`
	ExperienceID       string  `json:"experience_id"`
	AttemptID          string  `json:"attempt_id"`
	KnowledgeID        string  `json:"knowledge_id"`
	KnowledgeScope     string  `json:"knowledge_scope,omitempty"`
	KnowledgeRevision  int64   `json:"knowledge_revision"`
	State              string  `json:"state"`
	ContextFingerprint string  `json:"context_fingerprint"`
	Deviation          *string `json:"deviation"`
	RecordedAt         string  `json:"recorded_at"`
	TransitionReason   string  `json:"transition_reason"`
}

type ApplicationRecord struct {
	ContractVersion    int     `json:"contract_version"`
	Kind               string  `json:"kind"`
	ID                 string  `json:"id"`
	Scope              string  `json:"scope"`
	ApplicationID      string  `json:"application_id"`
	PreviousEventID    *string `json:"previous_event_id"`
	ExperienceID       string  `json:"experience_id"`
	AttemptID          string  `json:"attempt_id"`
	KnowledgeID        string  `json:"knowledge_id"`
	KnowledgeScope     string  `json:"knowledge_scope,omitempty"`
	KnowledgeRevision  int64   `json:"knowledge_revision"`
	State              string  `json:"state"`
	ContextFingerprint string  `json:"context_fingerprint"`
	Deviation          *string `json:"deviation"`
	RecordedAt         string  `json:"recorded_at"`
	TransitionReason   string  `json:"transition_reason"`
}

type ApplicationReadRecord struct {
	ApplicationRecord
	Current bool `json:"current"`
}

func (r ApplicationRecordRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r ApplicationRecordRequest) Canonical() (ApplicationRecordRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.Key, 256) || !validText(r.ApplicationID, 256) || !validText(r.ExperienceID, 256) ||
		!validText(r.AttemptID, 256) || !validText(r.KnowledgeID, 256) || r.KnowledgeRevision < 1 ||
		r.PreviousEventID != nil && !validText(*r.PreviousEventID, 256) {
		return r, NewError("INVALID_REQUEST", "Supply a key, application, experience and attempt IDs, the exact knowledge revision and a previous event ID or null.")
	}
	if r.KnowledgeScope != "" && r.KnowledgeScope != "global" {
		return r, NewError("INVALID_REQUEST", "Omit knowledge_scope for project knowledge or select global for a published revision.")
	}
	switch r.State {
	case "seen", "applied", "skipped":
	default:
		return r, NewError("INVALID_REQUEST", "Choose seen, applied or skipped for the application event.")
	}
	if !validText(r.ContextFingerprint, 256) || !validLearningText(r.TransitionReason) {
		return r, NewError("INVALID_REQUEST", "Supply the target context fingerprint and a reason for this application transition.")
	}
	if d := r.Deviation; d != nil && (!utf8.ValidString(*d) || strings.ContainsRune(*d, 0) || utf8.RuneCountInString(*d) > 4000) {
		return r, NewError("INVALID_REQUEST", "Supply a deviation of at most 4000 characters, or null.")
	}
	var err error
	r.RecordedAt, err = canonicalTimestamp(r.RecordedAt)
	if err != nil {
		return r, err
	}
	_, err = CanonicalLearningJSON(r)
	return r, err
}

func (r ApplicationRecordRequest) Record(id string) ApplicationRecord {
	return ApplicationRecord{
		ContractVersion: 1, Kind: "application", ID: id, Scope: r.Scope, ApplicationID: r.ApplicationID,
		PreviousEventID: r.PreviousEventID, ExperienceID: r.ExperienceID, AttemptID: r.AttemptID,
		KnowledgeID: r.KnowledgeID, KnowledgeScope: r.KnowledgeScope, KnowledgeRevision: r.KnowledgeRevision, State: r.State,
		ContextFingerprint: r.ContextFingerprint, Deviation: r.Deviation, RecordedAt: r.RecordedAt,
		TransitionReason: r.TransitionReason,
	}
}

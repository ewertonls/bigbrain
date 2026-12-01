package protocol

import "unicode/utf8"

type AttemptRecordRequest struct {
	Scope             string   `json:"scope"`
	Key               string   `json:"key"`
	ExperienceID      string   `json:"experience_id"`
	Approach          string   `json:"approach"`
	EvidenceIDs       []string `json:"evidence_ids"`
	PreviousAttemptID *string  `json:"previous_attempt_id"`
}

type AttemptRecord struct {
	ContractVersion   int      `json:"contract_version"`
	Kind              string   `json:"kind"`
	ID                string   `json:"id"`
	Scope             string   `json:"scope"`
	ExperienceID      string   `json:"experience_id"`
	Approach          string   `json:"approach"`
	EvidenceIDs       []string `json:"evidence_ids"`
	PreviousAttemptID *string  `json:"previous_attempt_id"`
}

type Verification struct {
	Kind             string   `json:"kind"`
	Assessor         string   `json:"assessor"`
	CheckDescription string   `json:"check_description"`
	EvidenceIDs      []string `json:"evidence_ids"`
}

type OutcomeAssessRequest struct {
	Scope                  string       `json:"scope"`
	Key                    string       `json:"key"`
	TargetKind             string       `json:"target_kind"`
	TargetID               string       `json:"target_id"`
	ExecutionID            string       `json:"execution_id"`
	Result                 string       `json:"result"`
	Verification           Verification `json:"verification"`
	ObservedAt             string       `json:"observed_at"`
	SupersedesAssessmentID *string      `json:"supersedes_assessment_id"`
	Utility                string       `json:"utility"`
	UtilityAssessor        *string      `json:"utility_assessor"`
	UtilityEvidenceIDs     []string     `json:"utility_evidence_ids"`
	UtilityRationale       *string      `json:"utility_rationale"`
}

type OutcomeRecord struct {
	ContractVersion        int          `json:"contract_version"`
	Kind                   string       `json:"kind"`
	ID                     string       `json:"id"`
	Scope                  string       `json:"scope"`
	TargetKind             string       `json:"target_kind"`
	TargetID               string       `json:"target_id"`
	ExecutionID            string       `json:"execution_id"`
	Result                 string       `json:"result"`
	Verification           Verification `json:"verification"`
	ObservedAt             string       `json:"observed_at"`
	SupersedesAssessmentID *string      `json:"supersedes_assessment_id"`
	Utility                string       `json:"utility"`
	UtilityAssessor        *string      `json:"utility_assessor"`
	UtilityEvidenceIDs     []string     `json:"utility_evidence_ids"`
	UtilityRationale       *string      `json:"utility_rationale"`
}

// Read-time conclusions stay separate from the original assessment and its
// retry identity. EffectiveUtility is reported only for application targets.
type OutcomeReadRecord struct {
	OutcomeRecord
	Effective             bool   `json:"effective"`
	IndependentlyVerified bool   `json:"independently_verified"`
	EffectiveUtility      string `json:"effective_utility,omitempty"`
}

func (r AttemptRecordRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r AttemptRecordRequest) Canonical() (AttemptRecordRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.Key, 256) || !validText(r.ExperienceID, 256) || !validLearningText(r.Approach) ||
		r.PreviousAttemptID != nil && !validText(*r.PreviousAttemptID, 256) {
		return r, NewError("INVALID_REQUEST", "Supply a key, experience ID, approach and previous attempt ID or null.")
	}
	var err error
	r.EvidenceIDs, err = canonicalEvidenceIDs(r.EvidenceIDs)
	if err != nil {
		return r, err
	}
	_, err = CanonicalLearningJSON(r)
	return r, err
}

func (r AttemptRecordRequest) Record(id string) AttemptRecord {
	return AttemptRecord{
		ContractVersion: 1, Kind: "attempt", ID: id, Scope: r.Scope, ExperienceID: r.ExperienceID,
		Approach: r.Approach, EvidenceIDs: r.EvidenceIDs, PreviousAttemptID: r.PreviousAttemptID,
	}
}

func (v Verification) canonical(result string) (Verification, error) {
	switch v.Kind {
	case "deterministic_check", "user_attestation":
		if (result == "success" || result == "failure" || result == "partial") && len(v.EvidenceIDs) == 0 {
			return v, NewError("INVALID_REQUEST", "This result requires evidence for its check or attestation.")
		}
	case "agent_assertion":
	default:
		return v, NewError("INVALID_REQUEST", "Choose an explicit verification kind.")
	}
	if !validText(v.Assessor, 256) || !validLearningText(v.CheckDescription) {
		return v, NewError("INVALID_REQUEST", "Verification requires an assessor and a description of what was checked or reported.")
	}
	var err error
	v.EvidenceIDs, err = canonicalEvidenceIDs(v.EvidenceIDs)
	return v, err
}

func (r OutcomeAssessRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r OutcomeAssessRequest) Canonical() (OutcomeAssessRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if r.TargetKind != "experience" && r.TargetKind != "attempt" && r.TargetKind != "application" {
		return r, NewError("INVALID_REQUEST", "Choose an experience, attempt or application as the assessment target.")
	}
	if !validText(r.Key, 256) || !validText(r.TargetID, 256) || !validText(r.ExecutionID, 256) ||
		r.SupersedesAssessmentID != nil && !validText(*r.SupersedesAssessmentID, 256) {
		return r, NewError("INVALID_REQUEST", "Supply a key, target ID, execution ID and superseded assessment ID or null.")
	}
	switch r.Result {
	case "success", "failure", "partial", "unknown", "blocked":
	default:
		return r, NewError("INVALID_REQUEST", "Choose success, failure, partial, unknown or blocked for the observed result.")
	}
	switch r.Utility {
	case "unknown":
	case "helpful", "harmful", "neutral":
		if r.TargetKind != "application" {
			return r, NewError("INVALID_REQUEST", "Experience and attempt assessments require unknown application utility.")
		}
		if r.UtilityAssessor == nil || r.UtilityRationale == nil || len(r.UtilityEvidenceIDs) == 0 {
			return r, NewError("INVALID_REQUEST", "Assessed application utility requires its own assessor, rationale and supporting evidence.")
		}
	default:
		return r, NewError("INVALID_REQUEST", "Choose helpful, harmful, neutral or unknown for application utility.")
	}
	if r.UtilityAssessor != nil && !validText(*r.UtilityAssessor, 256) ||
		r.UtilityRationale != nil && (!validLearningText(*r.UtilityRationale) || utf8.RuneCountInString(*r.UtilityRationale) > 4000) {
		return r, NewError("INVALID_REQUEST", "Supply valid utility attribution and a concise rationale, or explicit nulls.")
	}
	var err error
	r.Verification, err = r.Verification.canonical(r.Result)
	if err != nil {
		return r, err
	}
	r.UtilityEvidenceIDs, err = canonicalEvidenceIDs(r.UtilityEvidenceIDs)
	if err != nil {
		return r, err
	}
	r.ObservedAt, err = canonicalTimestamp(r.ObservedAt)
	if err != nil {
		return r, err
	}
	_, err = CanonicalLearningJSON(r)
	return r, err
}

func (r OutcomeAssessRequest) Record(id string) OutcomeRecord {
	return OutcomeRecord{
		ContractVersion: 1, Kind: "outcome", ID: id, Scope: r.Scope, TargetKind: r.TargetKind, TargetID: r.TargetID,
		ExecutionID: r.ExecutionID, Result: r.Result, Verification: r.Verification, ObservedAt: r.ObservedAt,
		SupersedesAssessmentID: r.SupersedesAssessmentID, Utility: r.Utility, UtilityAssessor: r.UtilityAssessor,
		UtilityEvidenceIDs: r.UtilityEvidenceIDs, UtilityRationale: r.UtilityRationale,
	}
}

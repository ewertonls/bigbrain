package protocol

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type Producer struct {
	Agent         string  `json:"agent"`
	Model         *string `json:"model"`
	PromptVersion string  `json:"prompt_version"`
	Source        string  `json:"source"`
}

type ContextOrigin struct {
	Origin string `json:"origin"`
	Source string `json:"source"`
}

type CheckReceipt struct {
	ExecutionID      string `json:"execution_id"`
	CheckDescription string `json:"check_description"`
	ArtifactRef      string `json:"artifact_ref"`
}

type EvidenceRecordRequest struct {
	Scope           string        `json:"scope"`
	Key             string        `json:"key"`
	Text            string        `json:"text"`
	Source          string        `json:"source"`
	Origin          string        `json:"origin"`
	EvidenceGroupID string        `json:"evidence_group_id"`
	ObservedAt      string        `json:"observed_at"`
	CheckReceipt    *CheckReceipt `json:"check_receipt"`
}

type ExperienceStartRequest struct {
	Scope          string                   `json:"scope"`
	Key            string                   `json:"key"`
	TaskID         string                   `json:"task_id"`
	Goal           string                   `json:"goal"`
	Context        TaskContext              `json:"context"`
	ContextOrigins map[string]ContextOrigin `json:"context_origins"`
	Producer       Producer                 `json:"producer"`
	StartedAt      string                   `json:"started_at"`
	EvidenceIDs    []string                 `json:"evidence_ids"`
	HostSessionID  *string                  `json:"host_session_id"`
}

type ExperienceReadRequest struct {
	Scope string `json:"scope"`
	ID    string `json:"id"`
}

type ExperienceRecord struct {
	ContractVersion int                      `json:"contract_version"`
	Kind            string                   `json:"kind"`
	ID              string                   `json:"id"`
	Scope           string                   `json:"scope"`
	TaskID          string                   `json:"task_id"`
	Goal            string                   `json:"goal"`
	Context         TaskContext              `json:"context"`
	ContextOrigins  map[string]ContextOrigin `json:"context_origins"`
	Producer        Producer                 `json:"producer"`
	StartedAt       string                   `json:"started_at"`
	EvidenceIDs     []string                 `json:"evidence_ids"`
	HostSessionID   *string                  `json:"host_session_id"`
}

type ExperienceReadResult struct {
	Experience   json.RawMessage   `json:"experience"`
	Attempts     []json.RawMessage `json:"attempts"`
	Assessments  []json.RawMessage `json:"assessments"`
	Applications []json.RawMessage `json:"applications"`
	EvidenceIDs  []string          `json:"evidence_ids"`
	Truncated    bool              `json:"truncated"`
}

func validOrigin(s string) bool {
	return s == "tool_result" || s == "user_statement" || s == "agent_summary"
}

func validLearningText(s string) bool {
	return validText(s, MaxLearningBytes) && utf8.RuneCountInString(s) <= 8000
}

func validateProjectScope(scope string) error {
	if !isProjectScope(scope) {
		return NewError("INVALID_SCOPE", "Choose an explicit project for this operation.")
	}
	return nil
}

// Go's RFC3339 parser also accepts a comma separator, invalid zone offsets
// and sub-nanosecond fractions that it silently truncates.
var learningTimeFormat = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}[Tt][0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,9}0*)?([Zz]|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

func canonicalTimestamp(s string) (string, error) {
	if learningTimeFormat.MatchString(s) {
		t, err := time.Parse(time.RFC3339Nano, strings.ToUpper(s))
		if err == nil {
			utc := t.UTC()
			if utc.Year() >= 0 && utc.Year() <= 9999 {
				return utc.Format(time.RFC3339Nano), nil
			}
		}
	}
	return "", NewError("INVALID_REQUEST", "Supply an RFC3339 timestamp representable in UTC at nanosecond precision.")
}

func (p Producer) Validate() error {
	if !validText(p.Agent, 256) || !validText(p.PromptVersion, 256) || !validText(p.Source, maxSourceBytes) ||
		p.Model != nil && !validText(*p.Model, 256) {
		return NewError("INVALID_REQUEST", "Supply an attributed producer, prompt version, source and a model or null.")
	}
	return nil
}

func validateContextOrigins(facts TaskContext, origins map[string]ContextOrigin) error {
	if err := facts.Validate(); err != nil {
		return err
	}
	if origins == nil || len(origins) != len(facts) {
		return NewError("INVALID_REQUEST", "Supply an origin and source for exactly the observed context keys.")
	}
	for key := range facts {
		entry := origins[key]
		if !validOrigin(entry.Origin) || !validText(entry.Source, maxSourceBytes) {
			return NewError("INVALID_REQUEST", "Each context observation requires its origin and nonblank source.")
		}
	}
	return nil
}

func canonicalEvidenceIDs(ids []string) ([]string, error) {
	if ids == nil || len(ids) > 100 {
		return nil, NewError("INVALID_REQUEST", "Supply an array of up to 100 distinct evidence IDs.")
	}
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	for i, id := range sorted {
		if !validText(id, 256) || i > 0 && id == sorted[i-1] {
			return nil, NewError("INVALID_REQUEST", "Evidence IDs must be valid and distinct.")
		}
	}
	return sorted, nil
}

func (r EvidenceRecordRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r EvidenceRecordRequest) Canonical() (EvidenceRecordRequest, error) {
	if err := validateScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.Key, 256) || !validText(r.EvidenceGroupID, 256) || !validLearningText(r.Text) ||
		!validText(r.Source, maxSourceBytes) || !validOrigin(r.Origin) {
		return r, NewError("INVALID_REQUEST", "Supply a key, evidence group, text, source and recognized evidence origin.")
	}
	if check := r.CheckReceipt; check != nil {
		if r.Origin != "tool_result" || !validText(check.ExecutionID, 256) ||
			!validLearningText(check.CheckDescription) || !validText(check.ArtifactRef, maxSourceBytes) {
			return r, NewError("INVALID_REQUEST", "A check receipt requires a tool result, execution ID, check description and artifact reference.")
		}
	}
	stamp, err := canonicalTimestamp(r.ObservedAt)
	if err != nil {
		return r, err
	}
	r.ObservedAt = stamp
	_, err = CanonicalLearningJSON(r)
	return r, err
}

func (r ExperienceStartRequest) Validate() error {
	_, err := r.Canonical()
	return err
}

func (r ExperienceStartRequest) Canonical() (ExperienceStartRequest, error) {
	if err := validateProjectScope(r.Scope); err != nil {
		return r, err
	}
	if !validText(r.Key, 256) || !validText(r.TaskID, 256) || !validLearningText(r.Goal) ||
		r.HostSessionID != nil && !validText(*r.HostSessionID, 256) {
		return r, NewError("INVALID_REQUEST", "Supply a key, stable task ID, goal and a host session ID or null.")
	}
	if err := r.Producer.Validate(); err != nil {
		return r, err
	}
	if err := validateContextOrigins(r.Context, r.ContextOrigins); err != nil {
		return r, err
	}
	stamp, err := canonicalTimestamp(r.StartedAt)
	if err != nil {
		return r, err
	}
	r.StartedAt = stamp
	r.EvidenceIDs, err = canonicalEvidenceIDs(r.EvidenceIDs)
	if err != nil {
		return r, err
	}
	_, err = CanonicalLearningJSON(r)
	return r, err
}

func (r ExperienceStartRequest) Record(id string) ExperienceRecord {
	return ExperienceRecord{
		ContractVersion: 1, Kind: "experience", ID: id, Scope: r.Scope, TaskID: r.TaskID,
		Goal: r.Goal, Context: r.Context, ContextOrigins: r.ContextOrigins,
		Producer: r.Producer, StartedAt: r.StartedAt, EvidenceIDs: r.EvidenceIDs, HostSessionID: r.HostSessionID,
	}
}

func (r ExperienceReadRequest) Validate() error {
	if err := validateProjectScope(r.Scope); err != nil {
		return err
	}
	if !validText(r.ID, 256) {
		return NewError("INVALID_REQUEST", "Supply the experience ID returned by the start operation.")
	}
	return nil
}

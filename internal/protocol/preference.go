package protocol

import (
	"strings"
	"unicode"
)

const maxPreferenceValueBytes = 512

// A new family has expected revision zero and receives a server-generated ID.
// A correction names the family and the positive head it is replacing.
type PreferenceDeclareRequest struct {
	Scope            string      `json:"scope"`
	Key              string      `json:"key"`
	UserID           string      `json:"user_id"`
	Topic            string      `json:"topic"`
	Value            string      `json:"value"`
	Origin           string      `json:"origin"`
	Source           string      `json:"source"`
	AppliesWhen      *Condition  `json:"applies_when"`
	ExcludedWhen     []Condition `json:"excluded_when"`
	PreferenceID     string      `json:"preference_id,omitempty"`
	ExpectedRevision int64       `json:"expected_revision"`
}

func (r PreferenceDeclareRequest) Validate() error {
	if err := validateScope(r.Scope); err != nil {
		return err
	}
	if !preferenceText(r.Key, 256) || r.ExpectedRevision < 0 ||
		(r.ExpectedRevision == 0) != (r.PreferenceID == "") ||
		r.PreferenceID != "" && !preferenceText(r.PreferenceID, 256) {
		return NewError("INVALID_REQUEST", "Supply a key, expected_revision zero for creation, or a preference ID and positive expected_revision for correction.")
	}
	if err := validatePreferenceFields(r.UserID, r.Topic, r.Value, r.Origin, r.Source); err != nil {
		return err
	}
	if err := validateConditions(r.AppliesWhen, r.ExcludedWhen); err != nil {
		return err
	}
	_, err := CanonicalLearningJSON(r)
	return err
}

type PreferenceRevision struct {
	ID           string      `json:"preference_id"`
	Revision     int64       `json:"revision"`
	Scope        string      `json:"scope"`
	UserID       string      `json:"user_id"`
	Topic        string      `json:"topic"`
	Value        string      `json:"value"`
	Origin       string      `json:"origin"`
	Source       string      `json:"source"`
	AppliesWhen  *Condition  `json:"applies_when"`
	ExcludedWhen []Condition `json:"excluded_when"`
}

func (r PreferenceRevision) Validate() error {
	if err := validateScope(r.Scope); err != nil {
		return err
	}
	if !preferenceText(r.ID, 256) || r.Revision < 1 {
		return NewError("INVALID_REQUEST", "A preference revision requires a valid family ID and a positive ordinal.")
	}
	if err := validatePreferenceFields(r.UserID, r.Topic, r.Value, r.Origin, r.Source); err != nil {
		return err
	}
	return validateConditions(r.AppliesWhen, r.ExcludedWhen)
}

func (r PreferenceRevision) Evaluate(context TaskContext) (ConditionResult, error) {
	return evaluateConditions(r.AppliesWhen, r.ExcludedWhen, context)
}

func preferenceText(s string, limit int) bool {
	return validText(s, limit) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func validatePreferenceFields(userID, topic, value, origin, source string) error {
	if !preferenceText(userID, 256) || !preferenceText(topic, 256) || !preferenceText(value, maxPreferenceValueBytes) ||
		origin != "explicit_user" || !validText(source, maxSourceBytes) {
		return NewError("INVALID_REQUEST", "Supply a user ID, topic, explicit_user origin, declaration source and plain preference value of up to 512 bytes.")
	}
	return nil
}

type PreferenceReadRequest struct {
	Scope        string `json:"scope"`
	UserID       string `json:"user_id"`
	PreferenceID string `json:"preference_id"`
	Revision     *int64 `json:"revision"`
}

func (r PreferenceReadRequest) Validate() error {
	if err := validateScope(r.Scope); err != nil {
		return err
	}
	if !preferenceText(r.UserID, 256) || !preferenceText(r.PreferenceID, 256) || r.Revision != nil && *r.Revision < 1 {
		return NewError("INVALID_REQUEST", "Supply a user ID, preference ID and a positive revision or null for the current head.")
	}
	return nil
}

type PreferenceDeleteRequest struct {
	Scope            string `json:"scope"`
	Key              string `json:"key"`
	UserID           string `json:"user_id"`
	PreferenceID     string `json:"preference_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}

func (r PreferenceDeleteRequest) Validate() error {
	if err := validateScope(r.Scope); err != nil {
		return err
	}
	if !preferenceText(r.UserID, 256) || !preferenceText(r.Key, 256) ||
		!preferenceText(r.PreferenceID, 256) || r.ExpectedRevision < 1 {
		return NewError("INVALID_REQUEST", "Supply a user ID, key, preference ID and a positive expected_revision to delete.")
	}
	return nil
}

type PreferenceQuery struct {
	UserID               string `json:"user_id"`
	Topic                string `json:"topic"`
	CurrentInstruction   string `json:"current_instruction,omitempty"`
	RepositoryConstraint string `json:"repository_constraint,omitempty"`
}

func (q PreferenceQuery) Validate() error {
	if !preferenceText(q.UserID, 256) || !preferenceText(q.Topic, 256) {
		return NewError("INVALID_REQUEST", "Select a user ID and topic for this preference query.")
	}
	if q.CurrentInstruction != "" && !preferenceText(q.CurrentInstruction, maxPreferenceValueBytes) ||
		q.RepositoryConstraint != "" && !preferenceText(q.RepositoryConstraint, maxPreferenceValueBytes) {
		return NewError("INVALID_REQUEST", "A current instruction or repository constraint must be a plain value of up to 512 bytes.")
	}
	return nil
}

type PreferenceAdviceRequest struct {
	TaskAdviceRequest
	Preference *PreferenceQuery `json:"preference,omitempty"`
}

func (r PreferenceAdviceRequest) Validate() error {
	if err := r.TaskAdviceRequest.Validate(); err != nil {
		return err
	}
	if r.Preference == nil {
		return NewError("INVALID_REQUEST", "Select a preference for this advice request.")
	}
	if err := r.Preference.Validate(); err != nil {
		return err
	}
	_, err := CanonicalLearningJSON(r)
	return err
}

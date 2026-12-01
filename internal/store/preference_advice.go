package store

import (
	"errors"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// The caller declares the topic and any current instructions. Never infer a
// preference, a user identity, or the authority of an instruction from prose.
func (s *Store) preferenceDecision(r protocol.PreferenceAdviceRequest) (protocol.PreferenceDecision, error) {
	q := r.Preference
	d := protocol.PreferenceDecision{Topic: q.Topic, Disposition: "selected"}
	switch {
	case q.CurrentInstruction != "" && q.RepositoryConstraint != "" && q.CurrentInstruction != q.RepositoryConstraint:
		d.Disposition, d.Reason = "withheld", "CURRENT_CONSTRAINT_CONFLICT"
		return d, nil
	case q.CurrentInstruction != "":
		d.Value, d.Reason = q.CurrentInstruction, "CURRENT_INSTRUCTION"
		return d, nil
	case q.RepositoryConstraint != "":
		d.Value, d.Reason = q.RepositoryConstraint, "REPOSITORY_CONSTRAINT"
		return d, nil
	}
	scopes := []string{r.Scope}
	if r.IncludeGlobal {
		scopes = append(scopes, "global")
	}
	d.Disposition, d.Reason = "withheld", "NO_APPLICABLE_PREFERENCE"
	for _, scope := range scopes {
		v, err := s.preferenceFor(scope, q.UserID, q.Topic)
		if errors.Is(err, errInvalidStoredPreference) {
			d.Reason = "INVALID_PREFERENCE"
			return d, nil
		}
		if err != nil {
			return d, err
		}
		if v == nil {
			continue
		}
		match, err := v.Evaluate(r.Context)
		if err != nil {
			d.Reason = "INVALID_PREFERENCE"
			return d, nil
		}
		if match.State == protocol.ConditionMismatch {
			d.Reason = "CONTEXT_MISMATCH"
			continue
		}
		d.Scope, d.PreferenceID, d.Revision = v.Scope, v.ID, v.Revision
		if match.State == protocol.ConditionUnknown {
			// An unresolved project exception may supersede the global default.
			d.Disposition, d.Reason, d.MissingFields = "conditional", "CONTEXT_MISSING", match.Missing
			return d, nil
		}
		d.Disposition, d.Value, d.Source = "selected", v.Value, protocol.AdviceSourceExcerpt(v.Source)
		d.Reason = "PROJECT_DEFAULT"
		if scope == "global" {
			d.Reason = "GLOBAL_DEFAULT"
		}
		return d, nil
	}
	return d, nil
}

func (s *Store) PreferenceAdvice(r protocol.PreferenceAdviceRequest) (protocol.TaskAdviceResult, error) {
	var empty protocol.TaskAdviceResult
	if err := r.Validate(); err != nil {
		return empty, err
	}
	d, err := s.preferenceDecision(r)
	if err != nil {
		return empty, err
	}
	// Reserve the requested topic as a whole before selecting technical advice.
	// The ordinary selector retains its full gate, ranking and omission logic.
	task := r.TaskAdviceRequest
	task.MaxContentBytes -= len(d.BriefingLine()) + 2
	if task.MaxContentBytes < len("No guidance.") {
		return empty, protocol.NewError("BUDGET_TOO_SMALL", "Increase max_content_bytes to fit the preference decision and task guidance.")
	}
	result, err := s.TaskAdvice(task)
	if err != nil {
		return empty, err
	}
	if err := result.AttachPreference(*r.Preference, d); err != nil {
		return empty, err
	}
	return result, nil
}

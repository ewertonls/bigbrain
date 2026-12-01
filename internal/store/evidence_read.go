package store

import (
	"encoding/json"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) ReadEvidence(r protocol.ExperienceReadRequest) (protocol.EvidenceReadResult, error) {
	var result protocol.EvidenceReadResult
	if err := r.Validate(); err != nil {
		return result, err
	}
	records, _, err := s.bundleEvidence(r.Scope, []string{r.ID})
	if err != nil {
		return result, err
	}
	if len(records) != 1 {
		return result, protocol.NewError("NOT_FOUND", "Evidence unavailable in the selected project.")
	}
	row := struct {
		*protocol.EvidenceReadResult
		Reason string `json:"invalid_reason"`
		By     string `json:"invalid_source"`
		At     string `json:"invalid_at"`
	}{EvidenceReadResult: &result}
	if err := json.Unmarshal(records[0], &row); err != nil {
		return result, err
	}
	if result.Status == "invalidated" {
		result.Invalidation = &protocol.Invalidation{Reason: row.Reason, Source: row.By, At: row.At}
	}
	return result, nil
}

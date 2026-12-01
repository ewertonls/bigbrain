package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const episodeAttempts = "MATCH (a:LearningAttempt {scope:$scope,experience_id:$id}) "

// The owning episode of an attempt assessment is derived from its scoped
// attempt. Never use the subset of attempt rows admitted to a briefing.
const episodeOutcomes = `MATCH (o:LearningOutcome {scope:$scope})
WHERE (o.target_kind='experience' AND o.target_id=$id)
   OR (o.target_kind='attempt' AND EXISTS {
     MATCH (a:LearningAttempt {scope:$scope,experience_id:$id}) WHERE a.id=o.target_id
   }) `

func storedEvidenceIDs(value any) ([]string, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, errors.New("invalid stored evidence list")
	}
	ids := make([]string, len(list))
	for i, v := range list {
		if ids[i], ok = v.(string); !ok {
			return nil, errors.New("invalid stored evidence ID")
		}
	}
	return ids, nil
}

type episodeHistory struct {
	result       *protocol.ExperienceReadResult
	remaining    int
	seenEvidence map[string]bool
}

// Account for the complete emitted envelope, including commas and the
// separately reported union of source IDs. Admit each record and its IDs
// together. Marking truncated changes "false" to the shorter "true".
func (h *episodeHistory) append(dst *[]json.RawMessage, record any, evidence []string) (bool, error) {
	data, err := json.Marshal(record)
	if err != nil {
		return false, err
	}
	size := len(data)
	if len(*dst) > 0 {
		size++
	}
	var additions []string
	for _, id := range evidence {
		if h.seenEvidence[id] {
			continue
		}
		h.seenEvidence[id] = true
		encoded, err := json.Marshal(id)
		if err != nil {
			return false, err
		}
		if len(h.result.EvidenceIDs)+len(additions) > 0 {
			size++
		}
		size += len(encoded)
		additions = append(additions, id)
	}
	if size > h.remaining {
		h.result.Truncated = true
		return false, nil
	}
	h.remaining -= size
	*dst = append(*dst, data)
	h.result.EvidenceIDs = append(h.result.EvidenceIDs, additions...)
	return true, nil
}

func (s *Store) loadEpisodeHistory(r protocol.ExperienceReadRequest, result *protocol.ExperienceReadResult) error {
	var base bytes.Buffer
	if err := protocol.Encode(&base, result, nil); err != nil {
		return err
	}
	h := episodeHistory{result: result, remaining: protocol.MaxLearningResponseBytes - base.Len(), seenEvidence: make(map[string]bool)}
	for _, id := range result.EvidenceIDs {
		h.seenEvidence[id] = true
	}
	params := map[string]any{"scope": r.Scope, "id": r.ID}
	// Small native result pages avoid materializing the entire history in Go.
	// The single daemon connection serializes the read across these queries.
	if err := s.scanEpisodeRows(episodeAttempts+`RETURN a.payload,a.evidence_ids
ORDER BY CAST(a.recorded_at AS TIMESTAMP_NS),a.id`, params, func(row []any) (bool, error) {
		var a protocol.AttemptRecord
		payload, ok := row[0].(string)
		if !ok {
			return false, errors.New("invalid stored attempt")
		}
		if err := json.Unmarshal([]byte(payload), &a); err != nil {
			return false, err
		}
		var err error
		a.EvidenceIDs, err = storedEvidenceIDs(row[1])
		if err != nil {
			return false, err
		}
		return h.append(&result.Attempts, a, a.EvidenceIDs)
	}); err != nil {
		return err
	}
	if !result.Truncated {
		err := s.scanEpisodeRows(episodeOutcomes+`RETURN o.payload,o.verification_evidence_ids,o.utility_evidence_ids,
NOT EXISTS { MATCH (next:LearningOutcome {scope:$scope}) WHERE next.supersedes_assessment_id=o.id } AS effective
ORDER BY CAST(o.recorded_at AS TIMESTAMP_NS),o.id`, params, func(row []any) (bool, error) {
			var o protocol.OutcomeReadRecord
			payload, ok := row[0].(string)
			effective, valid := row[3].(bool)
			if !ok || !valid {
				return false, errors.New("invalid stored assessment")
			}
			if err := json.Unmarshal([]byte(payload), &o.OutcomeRecord); err != nil {
				return false, err
			}
			var err error
			o.Verification.EvidenceIDs, err = storedEvidenceIDs(row[1])
			if err != nil {
				return false, err
			}
			o.UtilityEvidenceIDs, err = storedEvidenceIDs(row[2])
			if err != nil {
				return false, err
			}
			o.Effective = effective
			if effective && o.Verification.Kind == "deterministic_check" && (o.Result == "success" || o.Result == "failure" || o.Result == "partial") {
				o.IndependentlyVerified, err = s.assessmentProof(r.Scope, o.TargetKind, o.TargetID, o.ExecutionID, o.Verification)
				if err != nil {
					return false, err
				}
			}
			return h.append(&result.Assessments, o, append(slices.Clone(o.Verification.EvidenceIDs), o.UtilityEvidenceIDs...))
		})
		if err != nil {
			return err
		}
	}
	slices.Sort(result.EvidenceIDs)
	return nil
}

func (s *Store) scanEpisodeRows(query string, params map[string]any, admit func([]any) (bool, error)) error {
	const pageSize = 16
	for skip := 0; ; skip += pageSize {
		params["skip"] = int64(skip)
		rows, err := s.query(query+" SKIP $skip LIMIT 16;", params)
		if err != nil {
			return err
		}
		for _, row := range rows {
			ok, err := admit(row)
			if err != nil || !ok {
				return err
			}
		}
		if len(rows) < pageSize {
			return nil
		}
	}
}

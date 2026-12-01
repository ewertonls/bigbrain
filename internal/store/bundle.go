package store

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Limit graph inspection as well as the emitted packet. Each individual write
// can name up to 100 sources. Episodes with broader evidence remain readable
// through their ordinary history, and a partial bundle cannot authorize a write.
const maxBundleSources = 256

func (s *Store) PrepareLearning(r protocol.LearningPrepareRequest) (protocol.LearningPrepareResult, error) {
	return s.prepareLearning(r, bundleSelection{})
}

type bundleSelection struct {
	excludeCandidate string
	restoreRevision  *int64
	publication      bool
}

func (s *Store) prepareLearning(r protocol.LearningPrepareRequest, selection bundleSelection) (protocol.LearningPrepareResult, error) {
	var result protocol.LearningPrepareResult
	if err := r.Validate(); err != nil {
		return result, err
	}
	history, err := s.readExperience(protocol.ExperienceReadRequest{Scope: r.Scope, ID: r.ExperienceID}, true)
	if err != nil {
		return result, err
	}
	var episode struct {
		protocol.ExperienceRecord
		Status               string   `json:"status"`
		MissingContextFields []string `json:"missing_context_fields"`
	}
	if err := json.Unmarshal(history.Experience, &episode.ExperienceRecord); err != nil {
		return result, err
	}
	episode.Status, err = s.ownedStatus(r.Scope, r.ExperienceID)
	if err != nil {
		return result, err
	}
	episode.MissingContextFields = episode.Context.MissingFields()
	data, err := json.Marshal(episode)
	if err != nil {
		return result, err
	}

	records := []json.RawMessage{data}
	refs := map[string]struct{}{}
	addRefs := func(ids []string) {
		for _, id := range ids {
			refs[id] = struct{}{}
		}
	}
	addRefs(episode.EvidenceIDs)
	for _, raw := range history.Attempts {
		var a protocol.AttemptRecord
		if err := json.Unmarshal(raw, &a); err != nil {
			return result, err
		}
		records = append(records, raw)
		addRefs(a.EvidenceIDs)
	}
	// Historical reads also contain the superseded assessments. Neither their
	// result nor a source cited only by one belongs to the current snapshot.
	for _, raw := range history.Assessments {
		var o protocol.OutcomeReadRecord
		if err := json.Unmarshal(raw, &o); err != nil {
			return result, err
		}
		if o.Effective {
			records = append(records, raw)
			addRefs(o.Verification.EvidenceIDs)
			addRefs(o.UtilityEvidenceIDs)
		}
	}
	records = append(records, history.Applications...)

	ids := slices.Sorted(maps.Keys(refs))
	truncated := history.Truncated
	if len(ids) > maxBundleSources {
		ids = ids[:maxBundleSources]
		truncated = true
	}
	evidence, partial, err := s.bundleEvidence(r.Scope, ids)
	if err != nil {
		return result, err
	}
	records = append(records, evidence...)
	related, incomplete, err := s.relatedBundleRecords(r.Scope, ids, r.Base, selection)
	if err != nil {
		return result, err
	}
	records = append(records, related...)
	return protocol.BuildLearningBundle(r, records, truncated || partial || incomplete)
}

// The same scoped projection serves both the episode's citations and the
// additional original claims identified by a visible reconciliation.
func (s *Store) bundleEvidence(scope string, ids []string) ([]json.RawMessage, bool, error) {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	truncated := len(ids) > maxBundleSources
	ids = ids[:min(len(ids), maxBundleSources)]
	var records []json.RawMessage
	remaining := protocol.MaxLearningResponseBytes
	for group := range slices.Chunk(ids, 8) {
		// A v8 memory can contain 64 KiB of text before JSON escaping. Small
		// native pages bound materialization even when all sources are large.
		rows, err := s.query(`UNWIND CAST($ids AS STRING[]) AS id
MATCH (m:Memory {scope:$scope,id:id})
WHERE NOT (m.memory_type IN ['lesson_proposal','lesson','reconciliation'])
RETURN m.id,m.memory_type,m.status,m.text,m.source,m.recorded_at,m.evidence_origin,m.evidence_group_id,m.observed_at,
m.check_receipt,m.invalid_reason,m.invalid_source,m.invalid_at,
EXISTS { MATCH (episode:LearningExperience {scope:$scope}) WHERE episode.id=m.id }
ORDER BY m.id;`, map[string]any{"scope": scope, "ids": group})
		if err != nil {
			return nil, false, err
		}
		if len(rows) != len(group) {
			truncated = true
		}
		for _, row := range rows {
			// Preserve SQL NULL for unrecorded legacy attributes. Tool text is
			// quoted evidence; check receipts are structured runner observations.
			var receipt json.RawMessage
			if row[9] != nil {
				value, ok := row[9].(string)
				if !ok || !json.Valid([]byte(value)) {
					return nil, false, errors.New("invalid evidence check receipt")
				}
				receipt = json.RawMessage(value)
			}
			// Earlier releases allowed an episode anchor among source IDs. Its
			// text is the intended goal, so expose it separately from observations.
			kind := "evidence"
			if row[13] == true {
				kind = "experience_reference"
			}
			data, err := json.Marshal(map[string]any{
				"contract_version": 1, "kind": kind, "scope": scope, "id": row[0], "memory_type": row[1],
				"status": row[2], "text": row[3], "source": row[4], "recorded_at": row[5],
				"origin": row[6], "evidence_group_id": row[7], "observed_at": row[8], "check_receipt": receipt,
				"invalid_reason": row[10], "invalid_source": row[11], "invalid_at": row[12],
			})
			if err != nil {
				return nil, false, err
			}
			if len(data) > remaining {
				return records, true, nil
			}
			remaining -= len(data)
			records = append(records, data)
		}
	}
	return records, truncated, nil
}

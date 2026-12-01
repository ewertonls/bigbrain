package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const episodeAttempts = "MATCH (a:LearningAttempt {scope:$scope,experience_id:$id}) "
const episodeApplications = "MATCH (app:LearningApplication {scope:$scope,experience_id:$id}) "
const episodeApplicationEvents = episodeApplications + "MATCH (ev:LearningApplicationEvent {scope:$scope}) WHERE ev.application_id=app.application_id "

// The owning episode of an attempt assessment is derived from its scoped
// attempt. Never use the subset of attempt rows admitted to a briefing.
const episodeOutcomes = `MATCH (o:LearningOutcome {scope:$scope})
WHERE (o.target_kind='experience' AND o.target_id=$id)
   OR (o.target_kind='attempt' AND EXISTS {
     MATCH (a:LearningAttempt {scope:$scope,experience_id:$id}) WHERE a.id=o.target_id
   })
   OR (o.target_kind='application' AND EXISTS {
     MATCH (app:LearningApplication {scope:$scope,experience_id:$id}) WHERE app.application_id=o.target_id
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

func (s *Store) loadEpisodeHistory(r protocol.ExperienceReadRequest, result *protocol.ExperienceReadResult, forBundle bool, maxBytes int) error {
	var base bytes.Buffer
	if err := protocol.Encode(&base, result, nil); err != nil {
		return err
	}
	h := episodeHistory{result: result, remaining: maxBytes - base.Len(), seenEvidence: make(map[string]bool)}
	for _, id := range result.EvidenceIDs {
		h.seenEvidence[id] = true
	}
	params := map[string]any{"scope": r.Scope, "id": r.ID}
	// Small native result pages avoid materializing the entire history in Go.
	// The single daemon connection serializes the read across these queries.
	if err := s.scanEpisodeRows(episodeAttempts+`RETURN a.payload,a.evidence_ids,a.id
ORDER BY CAST(a.recorded_at AS TIMESTAMP_NS),a.id`, params, func(row []any) (bool, error) {
		var a protocol.AttemptRecord
		payload, ok := row[0].(string)
		if !ok {
			return false, errors.New("invalid stored attempt")
		}
		if err := json.Unmarshal([]byte(payload), &a); err != nil {
			return false, err
		}
		if a.Scope != r.Scope || a.ExperienceID != r.ID || a.ID != row[2] {
			return false, errors.New("invalid stored attempt ownership")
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
	assessedApplications := map[string]bool{}
	if !result.Truncated {
		const effective = "NOT EXISTS { MATCH (next:LearningOutcome {scope:$scope}) WHERE next.supersedes_assessment_id=o.id }"
		query := episodeOutcomes
		effectiveColumn := effective
		if forBundle {
			// Previous judgments cannot consume the material snapshot's budget.
			query += " WITH o WHERE " + effective + " "
			effectiveColumn = "true"
		}
		err := s.scanEpisodeRows(query+`RETURN o.payload,o.verification_evidence_ids,o.utility_evidence_ids,`+effectiveColumn+` AS effective,o.id,o.target_kind,o.target_id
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
			if o.Scope != r.Scope || o.ID != row[4] || o.TargetKind != row[5] || o.TargetID != row[6] {
				return false, errors.New("invalid assessment ownership")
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
				o.IndependentlyVerified, err = s.episodeVerification(o)
				if err != nil {
					return false, err
				}
			}
			if o.TargetKind == "application" {
				o.EffectiveUtility = "unknown"
				if effective && o.Utility != "unknown" && len(o.UtilityEvidenceIDs) > 0 {
					supported, err := s.currentUtilitySupported(o)
					if err != nil {
						return false, err
					}
					if supported {
						o.EffectiveUtility = o.Utility
					}
				}
				if forBundle && effective {
					assessedApplications[o.TargetID] = true
				}
			}
			return h.append(&result.Assessments, o, append(slices.Clone(o.Verification.EvidenceIDs), o.UtilityEvidenceIDs...))
		})
		if err != nil {
			return err
		}
	}
	if !result.Truncated && (!forBundle || len(assessedApplications) > 0) {
		query := episodeApplicationEvents
		if forBundle {
			// Incidental exposures do not consume space in the material snapshot.
			query += " AND ev.id=app.current_event_id AND app.application_id IN CAST($assessed AS STRING[]) "
			params["assessed"] = slices.Sorted(maps.Keys(assessedApplications))
		}
		err := s.scanEpisodeRows(query+`RETURN ev.payload,ev.id=app.current_event_id AS current,ev.id,ev.application_id,ev.state,app.knowledge_id,app.knowledge_revision,app.attempt_id,
coalesce(app.knowledge_scope,app.scope)
ORDER BY CAST(ev.recorded_at AS TIMESTAMP_NS),ev.previous_event_id IS NOT NULL,ev.id`, params, func(row []any) (bool, error) {
			var event protocol.ApplicationReadRecord
			payload, ok := row[0].(string)
			current, valid := row[1].(bool)
			if !ok || !valid {
				return false, errors.New("invalid stored application event")
			}
			if err := json.Unmarshal([]byte(payload), &event.ApplicationRecord); err != nil {
				return false, err
			}
			knowledgeScope := event.KnowledgeScope
			if knowledgeScope == "" {
				knowledgeScope = r.Scope
			}
			if event.KnowledgeScope != "" && event.KnowledgeScope != "global" ||
				event.Scope != r.Scope || event.ExperienceID != r.ID || event.ID != row[2] || event.ApplicationID != row[3] ||
				event.State != row[4] || event.KnowledgeID != row[5] || event.KnowledgeRevision != row[6] || event.AttemptID != row[7] || knowledgeScope != row[8] {
				return false, errors.New("invalid application event ownership")
			}
			event.Current = current
			if forBundle {
				delete(assessedApplications, event.ApplicationID)
			}
			return h.append(&result.Applications, event, nil)
		})
		if err != nil {
			return err
		}
		if forBundle && len(assessedApplications) > 0 {
			result.Truncated = true
		}
	}
	slices.Sort(result.EvidenceIDs)
	return nil
}

func (s *Store) episodeVerification(o protocol.OutcomeReadRecord) (bool, error) {
	if o.TargetKind == "application" {
		rows, err := s.query(`MATCH (app:LearningApplication {id:$pk,scope:$scope,knowledge_scope:'global'}), (o:LearningOutcome {scope:$scope,id:$outcome})
RETURN o.original_verification_evidence_count;`, map[string]any{"scope": o.Scope, "pk": applicationKey(o.Scope, o.TargetID), "outcome": o.ID})
		if err != nil {
			return false, err
		}
		if len(rows) > 0 {
			verdict, err := s.transferVerification(o, rows[0][0])
			return verdict != "", err
		}
	}
	return s.assessmentProof(o.Scope, o.TargetKind, o.TargetID, o.ExecutionID, o.Verification)
}

// Only application assessments carry a v12 source count. After DETACH the
// surviving IDs alone cannot distinguish a complete from a partial proof.
func (s *Store) currentUtilitySupported(o protocol.OutcomeReadRecord) (bool, error) {
	rows, err := s.query(`MATCH (o:LearningOutcome {scope:$scope,id:$id,target_kind:'application'}) RETURN o.original_utility_evidence_count;`, map[string]any{"scope": o.Scope, "id": o.ID})
	if err != nil || len(rows) != 1 || rows[0][0] != int64(len(o.UtilityEvidenceIDs)) {
		return false, err
	}
	return s.applicationUtilitySupported(o.Scope, o.TargetID, o.UtilityEvidenceIDs)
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

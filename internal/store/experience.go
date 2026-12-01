package store

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) RecordEvidence(request protocol.EvidenceRecordRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("evidence-record-v1", r.Scope, r.Key, "", body, func(id string) error {
		var receipt any
		if r.CheckReceipt != nil {
			payload, err := protocol.CanonicalLearningJSON(r.CheckReceipt)
			if err != nil {
				return err
			}
			receipt = string(payload)
		}
		_, err := s.query(`CREATE (:Memory {id:$id, scope:$scope, text:$text, source:$source,
recorded_at:$now, memory_type:'observation', status:'active', evidence_origin:$origin,
evidence_group_id:$groupID, observed_at:$observed, check_receipt:$receipt});`, map[string]any{
			"id": id, "scope": r.Scope, "text": r.Text, "source": r.Source,
			"now": time.Now().UTC().Format(time.RFC3339Nano), "origin": r.Origin,
			"groupID": r.EvidenceGroupID, "observed": r.ObservedAt, "receipt": receipt,
		})
		return err
	})
}

// Check the complete normalized ID set in the transaction that attaches it.
// A miss, a foreign source and an inactive source have identical errors.
func (s *Store) checkOriginalEvidence(scope string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.query(originalEvidence+`
AND NOT EXISTS { MATCH (episode:LearningExperience {scope:$scope}) WHERE episode.id=e.id }
RETURN count(DISTINCT e.id);`, map[string]any{"ids": ids, "scope": scope})
	if err != nil {
		return err
	}
	if len(rows) != 1 || rows[0][0] != int64(len(ids)) {
		return unavailableEvidence()
	}
	return nil
}

func (s *Store) StartExperience(request protocol.ExperienceStartRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("experience-start-v1", r.Scope, r.Key, "", body, func(id string) error {
		if err := s.checkOriginalEvidence(r.Scope, r.EvidenceIDs); err != nil {
			return err
		}
		record := r.Record(id)
		// Enforce the byte limit including the generated identity and wire tags.
		if _, err := protocol.CanonicalLearningJSON(record); err != nil {
			return err
		}
		// The typed list owns the references. Reconstruct this field at read
		// time so detached IDs never survive in a second copy of the payload.
		record.EvidenceIDs = []string{}
		payload, err := protocol.CanonicalLearningJSON(record)
		if err != nil {
			return err
		}
		var hostSession, evidence any
		if r.HostSessionID != nil {
			hostSession = *r.HostSessionID
		}
		if len(r.EvidenceIDs) != 0 {
			evidence = r.EvidenceIDs
		}
		// The native Go binding cannot bind a zero-length list. Bind null for
		// an empty set and store a typed empty list in the graph.
		_, err = s.query(`CREATE (:Memory {id:$id, scope:$scope, text:$goal, source:$source,
recorded_at:$now, memory_type:'episodic', status:'active'}),
(:LearningExperience {id:$id, scope:$scope, task_id:$task, host_session_id:$host,
evidence_ids:coalesce(CAST($evidence AS STRING[]), CAST([] AS STRING[])), payload:$payload, recorded_at:$now});`, map[string]any{
			"id": id, "scope": r.Scope, "goal": r.Goal, "source": r.Producer.Source,
			"now": time.Now().UTC().Format(time.RFC3339Nano), "task": r.TaskID,
			"host": hostSession, "evidence": evidence, "payload": string(payload),
		})
		return err
	})
}

func (s *Store) ReadExperience(r protocol.ExperienceReadRequest) (protocol.ExperienceReadResult, error) {
	return s.readExperience(r, false)
}

func (s *Store) readExperience(r protocol.ExperienceReadRequest, forBundle bool) (protocol.ExperienceReadResult, error) {
	result, err := s.experienceBase(r)
	if err == nil {
		err = s.loadEpisodeHistory(r, &result, forBundle, protocol.MaxLearningResponseBytes)
	}
	return result, err
}

func (s *Store) experienceBase(r protocol.ExperienceReadRequest) (protocol.ExperienceReadResult, error) {
	var result protocol.ExperienceReadResult
	if err := r.Validate(); err != nil {
		return result, err
	}
	rows, err := s.query(`MATCH (e:LearningExperience {id:$id,scope:$scope}),
(m:Memory {id:$id,scope:$scope}) RETURN CASE WHEN size(e.payload)<=65536 THEN e.payload ELSE NULL END,e.evidence_ids,e.task_id;`, map[string]any{"id": r.ID, "scope": r.Scope})
	if err != nil {
		return result, err
	}
	if len(rows) == 0 {
		return result, protocol.NewError("NOT_FOUND", "Experience not found in the selected project.")
	}
	payload, ok := rows[0][0].(string)
	if !ok {
		return result, errors.New("invalid stored experience")
	}
	var record protocol.ExperienceRecord
	if len(payload) > protocol.MaxLearningBytes || json.Unmarshal([]byte(payload), &record) != nil || record.ContractVersion != 1 ||
		record.Kind != "experience" || record.ID != r.ID || record.Scope != r.Scope || record.TaskID != rows[0][2] {
		return result, errors.New("invalid stored experience ownership")
	}
	record.EvidenceIDs, err = storedEvidenceIDs(rows[0][1])
	if err != nil {
		return result, err
	}
	result.Experience, err = protocol.CanonicalLearningJSON(record)
	if err != nil {
		return result, err
	}
	result.EvidenceIDs = record.EvidenceIDs
	result.Attempts, result.Assessments, result.Applications = []json.RawMessage{}, []json.RawMessage{}, []json.RawMessage{}
	return result, nil
}

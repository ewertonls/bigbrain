package store

import (
	"encoding/json"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// The binding cannot bind empty lists or Go pointers as Cypher parameters.
// Writes coalesce a null list parameter back to a typed empty list.
func evidenceParameter(ids []string) any {
	if len(ids) == 0 {
		return nil
	}
	return ids
}

func stringParameter(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func (s *Store) requireAssessmentTarget(scope, kind, id string) error {
	var query string
	switch kind {
	case "experience":
		query = `MATCH (e:LearningExperience {scope:$scope,id:$id}),
(m:Memory {scope:$scope,id:$id,status:'active'}) RETURN e.id;`
	case "attempt":
		query = `MATCH (a:LearningAttempt {id:$id,scope:$scope}),
(e:LearningExperience {scope:$scope}), (m:Memory {scope:$scope,status:'active'})
WHERE a.experience_id=e.id AND e.id=m.id RETURN a.id;`
	default:
		return protocol.NewError("INVALID_REQUEST", "Select an experience or attempt as the assessment target.")
	}
	rows, err := s.query(query, map[string]any{"scope": scope, "id": id})
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return protocol.NewError("NOT_FOUND", "Target unavailable in the selected project.")
	}
	return nil
}

func (s *Store) RecordAttempt(request protocol.AttemptRecordRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("attempt-record-v1", r.Scope, r.Key, "", body, func(id string) error {
		if err := s.requireAssessmentTarget(r.Scope, "experience", r.ExperienceID); err != nil {
			return err
		}
		if r.PreviousAttemptID != nil {
			rows, err := s.query(`MATCH (a:LearningAttempt {id:$previous,scope:$scope,experience_id:$experience}) RETURN a.id;`,
				map[string]any{"scope": r.Scope, "experience": r.ExperienceID, "previous": *r.PreviousAttemptID})
			if err != nil {
				return err
			}
			if len(rows) != 1 {
				return protocol.NewError("NOT_FOUND", "Previous attempt unavailable in this experience.")
			}
		}
		if err := s.checkOriginalEvidence(r.Scope, r.EvidenceIDs); err != nil {
			return err
		}
		record := r.Record(id)
		if _, err := protocol.CanonicalLearningJSON(record); err != nil {
			return err
		}
		record.EvidenceIDs = []string{}
		payload, err := protocol.CanonicalLearningJSON(record)
		if err != nil {
			return err
		}
		_, err = s.query(`CREATE (:LearningAttempt {id:$id,scope:$scope,experience_id:$experience,
previous_attempt_id:$previous,evidence_ids:coalesce(CAST($evidence AS STRING[]), CAST([] AS STRING[])),
payload:$payload,recorded_at:$at});`, map[string]any{
			"id": id, "scope": r.Scope, "experience": r.ExperienceID, "previous": stringParameter(r.PreviousAttemptID),
			"evidence": evidenceParameter(r.EvidenceIDs), "payload": string(payload), "at": time.Now().UTC().Format(time.RFC3339Nano),
		})
		return err
	})
}

// An actual check must have been attached to this target, and its runner's
// receipt must cover the reported execution and check. Episodes include the
// observations from their attempts; siblings do not inherit each other's checks.
func (s *Store) assessmentProof(scope, targetKind, targetID, executionID string, v protocol.Verification) (bool, error) {
	if len(v.EvidenceIDs) == 0 || v.Kind == "agent_assertion" {
		return false, nil
	}
	const cited = originalEvidence + " WITH e MATCH "
	const attached = " WHERE e.id IN owner.evidence_ids RETURN DISTINCT e.id, e.evidence_origin, e.check_receipt"
	var query string
	switch targetKind {
	case "attempt":
		query = cited + "(owner:LearningAttempt {scope:$scope,id:$target})" + attached
	case "experience":
		query = cited + "(owner:LearningExperience {scope:$scope,id:$target})" + attached +
			" UNION " + cited + "(owner:LearningAttempt {scope:$scope,experience_id:$target})" + attached
	case "application":
		query = cited + `(app:LearningApplication {scope:$scope,application_id:$target}),
(event:LearningApplicationEvent {scope:$scope,application_id:$target,state:'applied'}), (owner:LearningAttempt {scope:$scope})
WHERE event.id=app.current_event_id AND owner.id=app.attempt_id AND owner.experience_id=app.experience_id
AND (e.id IN owner.evidence_ids OR e.evidence_group_id=owner.id)
RETURN DISTINCT e.id,e.evidence_origin,e.check_receipt`
	default:
		return false, nil
	}
	rows, err := s.query(query+";", map[string]any{"scope": scope, "target": targetID, "ids": v.EvidenceIDs})
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if v.Kind == "user_attestation" && row[1] == "user_statement" {
			return true, nil
		}
		if v.Kind != "deterministic_check" || row[1] != "tool_result" {
			continue
		}
		raw, ok := row[2].(string)
		if !ok {
			continue
		}
		var receipt protocol.CheckReceipt
		if err := json.Unmarshal([]byte(raw), &receipt); err != nil {
			return false, err
		}
		if receipt.ExecutionID == executionID && receipt.CheckDescription == v.CheckDescription && receipt.ArtifactRef != "" {
			return true, nil
		}
	}
	return false, nil
}

func (s *Store) checkAssessmentPredecessor(r protocol.OutcomeAssessRequest) error {
	const stale = "The current assessment of this target and execution does not match the requested predecessor."
	if r.SupersedesAssessmentID == nil {
		rows, err := s.query(`MATCH (o:LearningOutcome {scope:$scope,target_kind:$kind,target_id:$target,execution_id:$execution}) RETURN o.id LIMIT 1;`,
			map[string]any{"scope": r.Scope, "kind": r.TargetKind, "target": r.TargetID, "execution": r.ExecutionID})
		if err != nil {
			return err
		}
		if len(rows) != 0 {
			return protocol.NewError("STALE_REVISION", stale)
		}
		return nil
	}
	// Scope the predecessor lookup before comparing its target, execution or
	// successor. A missing ID and a foreign ID must be indistinguishable.
	rows, err := s.query(`MATCH (o:LearningOutcome {scope:$scope,id:$id})
OPTIONAL MATCH (next:LearningOutcome {scope:$scope,supersedes_assessment_id:$id})
RETURN o.target_kind,o.target_id,o.execution_id,next.id LIMIT 1;`,
		map[string]any{"scope": r.Scope, "id": *r.SupersedesAssessmentID})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return protocol.NewError("NOT_FOUND", "Assessment unavailable in the selected project.")
	}
	p := rows[0]
	if p[0] != r.TargetKind || p[1] != r.TargetID || p[2] != r.ExecutionID || p[3] != nil {
		return protocol.NewError("STALE_REVISION", stale)
	}
	return nil
}

func (s *Store) AssessOutcome(request protocol.OutcomeAssessRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("outcome-assess-v1", r.Scope, r.Key, "", body, func(id string) error {
		if r.TargetKind != "application" {
			if err := s.requireAssessmentTarget(r.Scope, r.TargetKind, r.TargetID); err != nil {
				return err
			}
		}
		if err := s.checkAssessmentPredecessor(r); err != nil {
			return err
		}
		if r.SupersedesAssessmentID != nil {
			if err := s.noticeAssessmentChange(r.Scope, *r.SupersedesAssessmentID); err != nil {
				return err
			}
		}
		for _, refs := range [][]string{r.Verification.EvidenceIDs, r.UtilityEvidenceIDs} {
			if err := s.checkOriginalEvidence(r.Scope, refs); err != nil {
				return err
			}
		}
		if r.TargetKind == "application" {
			if err := s.checkApplicationAssessment(r); err != nil {
				return err
			}
		}
		if r.Verification.Kind != "agent_assertion" && (r.Result == "success" || r.Result == "failure" || r.Result == "partial") {
			proved, err := s.assessmentProof(r.Scope, r.TargetKind, r.TargetID, r.ExecutionID, r.Verification)
			if err != nil {
				return err
			}
			if !proved {
				return protocol.NewError("INVALID_REQUEST", "Cite a matching check receipt or user statement attached to this assessment target.")
			}
		}
		record := r.Record(id)
		if _, err := protocol.CanonicalLearningJSON(record); err != nil {
			return err
		}
		record.Verification.EvidenceIDs, record.UtilityEvidenceIDs = []string{}, []string{}
		payload, err := protocol.CanonicalLearningJSON(record)
		if err != nil {
			return err
		}
		_, err = s.query(`CREATE (:LearningOutcome {id:$id,scope:$scope,target_kind:$kind,target_id:$target,execution_id:$execution,
supersedes_assessment_id:$previous,result:$result,verification_kind:$verification,
verification_evidence_ids:coalesce(CAST($evidence AS STRING[]), CAST([] AS STRING[])),
utility:$utility,utility_evidence_ids:coalesce(CAST($utilityIDs AS STRING[]), CAST([] AS STRING[])),
original_verification_evidence_count:$verificationCount,original_utility_evidence_count:$utilityCount,payload:$payload,recorded_at:$at});`, map[string]any{
			"id": id, "scope": r.Scope, "kind": r.TargetKind, "target": r.TargetID, "execution": r.ExecutionID,
			"previous": stringParameter(r.SupersedesAssessmentID), "result": r.Result, "verification": r.Verification.Kind,
			"evidence": evidenceParameter(r.Verification.EvidenceIDs), "utility": r.Utility, "utilityIDs": evidenceParameter(r.UtilityEvidenceIDs),
			"verificationCount": int64(len(r.Verification.EvidenceIDs)), "utilityCount": int64(len(r.UtilityEvidenceIDs)),
			"payload": string(payload), "at": time.Now().UTC().Format(time.RFC3339Nano),
		})
		return err
	})
}

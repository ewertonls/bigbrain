package store

import (
	"encoding/json"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const transferInspectionLimit = 128

func (s *Store) transferResults(scope, family string, revision int64) (*protocol.TransferResults, error) {
	return s.revisionApplicationResults(scope, "global", family, revision)
}

func (s *Store) revisionApplicationResults(scope, owner, family string, revision int64) (*protocol.TransferResults, error) {
	if project, ok := strings.CutPrefix(scope, "project:"); !ok || !protocol.ValidProjectID(project) {
		return nil, protocol.NewError("INVALID_SCOPE", "Choose a target project for transfer results.")
	}
	if owner != scope && owner != "global" {
		return nil, protocol.NewError("INVALID_SCOPE", "Choose a local or public knowledge revision for the target project.")
	}
	// Local events omit knowledge_scope. Local application heads written
	// before public transfer also lack the physical knowledge_scope field.
	eventScope := ""
	if owner == "global" {
		eventScope = "global"
	}
	result := &protocol.TransferResults{Scope: scope, State: "untested"}
	apps, err := s.query(`MATCH (a:LearningApplication {scope:$scope,knowledge_id:$family,knowledge_revision:$revision})
WHERE coalesce(a.knowledge_scope,a.scope)=$owner
MATCH (event:LearningApplicationEvent {id:a.current_event_id,application_id:a.application_id,scope:$scope,state:'applied'}),
      (attempt:LearningAttempt {id:a.attempt_id,scope:$scope,experience_id:a.experience_id}),
      (ep:LearningExperience {id:a.experience_id,scope:$scope}),(anchor:Memory {id:a.experience_id,scope:$scope,status:'active'})
RETURN a.id,a.application_id,a.experience_id,a.attempt_id,event.id,event.previous_event_id,
CASE WHEN size(event.payload)<=$bytes THEN event.payload ELSE NULL END
ORDER BY a.application_id,a.id LIMIT $limit;`,
		map[string]any{"scope": scope, "owner": owner, "family": family, "revision": revision, "bytes": int64(protocol.MaxLearningBytes), "limit": int64(transferInspectionLimit + 1)})
	if err != nil {
		return nil, err
	}
	if len(apps) > transferInspectionLimit {
		result.State = "incomplete"
		apps = apps[:transferInspectionLimit]
	}
	var ids []string
	episodes := make(map[string]string)
	observations := make(map[string]map[string]bool)
	for _, app := range apps {
		id, idOK := app[1].(string)
		episode, episodeOK := app[2].(string)
		var event protocol.ApplicationRecord
		payload, ok := app[6].(string)
		if !idOK || id == "" || !episodeOK || episode == "" || app[0] != applicationKey(scope, id) ||
			!ok || len(payload) > protocol.MaxLearningBytes || json.Unmarshal([]byte(payload), &event) != nil ||
			event.ContractVersion != 1 || event.Kind != "application" || event.ID != app[4] || event.Scope != scope || event.State != "applied" ||
			event.ApplicationID != id || event.ExperienceID != episode || event.AttemptID != app[3] || stringParameter(event.PreviousEventID) != app[5] ||
			event.KnowledgeScope != eventScope || event.KnowledgeID != family || event.KnowledgeRevision != revision {
			result.State = "incomplete"
			continue
		}
		ids = append(ids, id)
		episodes[id] = episode
		if observations[episode] == nil {
			observations[episode] = map[string]bool{}
		}
	}
	result.Applications, result.Episodes = len(episodes), len(observations)
	if len(ids) == 0 {
		return result, nil
	}
	// Filter the exact target, applications and live judgments before the
	// limit. Other projects, revisions, exposures and corrected judgments
	// cannot spend this inspection budget.
	rows, err := s.query(`MATCH (o:LearningOutcome {scope:$scope,target_kind:'application'})
WHERE o.target_id IN CAST($ids AS STRING[]) AND NOT EXISTS {MATCH (n:LearningOutcome {scope:$scope}) WHERE n.supersedes_assessment_id=o.id}
RETURN o.target_id,o.id,CASE WHEN size(o.payload)<=$bytes THEN o.payload ELSE NULL END,
CASE WHEN size(o.verification_evidence_ids)<=100 THEN o.verification_evidence_ids ELSE NULL END,
CASE WHEN size(o.utility_evidence_ids)<=100 THEN o.utility_evidence_ids ELSE NULL END,
o.original_verification_evidence_count,o.execution_id,o.result,o.verification_kind,o.utility
ORDER BY o.target_id,o.id LIMIT $limit;`, map[string]any{"scope": scope, "ids": ids, "bytes": int64(protocol.MaxLearningBytes), "limit": int64(transferInspectionLimit + 1)})
	if err != nil {
		return nil, err
	}
	if len(rows) > transferInspectionLimit {
		result.State = "incomplete"
		rows = rows[:transferInspectionLimit]
	}
	counts := map[string]*int{"success": &result.VerifiedSuccess, "failure": &result.VerifiedFailure, "partial": &result.VerifiedPartial,
		"helpful": &result.Helpful, "neutral": &result.Neutral, "harmful": &result.Harmful}
	for _, row := range rows {
		o, ok := transferOutcome(scope, row)
		if !ok {
			result.State = "incomplete"
			continue
		}
		verified, err := s.transferVerification(o, row[5])
		if err != nil {
			return nil, err
		}
		utility := ""
		if o.Utility == "helpful" || o.Utility == "neutral" || o.Utility == "harmful" {
			if o.UtilityAssessor == nil || strings.TrimSpace(*o.UtilityAssessor) == "" || o.UtilityRationale == nil || strings.TrimSpace(*o.UtilityRationale) == "" {
				result.State = "incomplete"
			} else {
				supported, err := s.currentUtilitySupported(o)
				if err != nil {
					return nil, err
				}
				if supported {
					utility = o.Utility
				}
			}
		}
		seen := observations[episodes[o.TargetID]]
		for _, category := range []string{verified, utility} {
			if counter := counts[category]; counter != nil && !seen[category] {
				seen[category] = true
				*counter++
				if result.State == "untested" {
					result.State = "observed"
				}
			}
		}
	}
	return result, nil
}

func transferOutcome(scope string, row []any) (protocol.OutcomeReadRecord, bool) {
	var o protocol.OutcomeReadRecord
	payload, ok := row[2].(string)
	if !ok || len(payload) > protocol.MaxLearningBytes || json.Unmarshal([]byte(payload), &o.OutcomeRecord) != nil ||
		o.ContractVersion != 1 || o.Kind != "outcome" || o.Scope != scope || o.TargetKind != "application" ||
		o.TargetID != row[0] || o.ID != row[1] || o.ExecutionID != row[6] || o.Result != row[7] || o.Verification.Kind != row[8] || o.Utility != row[9] {
		return o, false
	}
	var vErr, uErr error
	o.Verification.EvidenceIDs, vErr = storedEvidenceIDs(row[3])
	o.UtilityEvidenceIDs, uErr = storedEvidenceIDs(row[4])
	return o, vErr == nil && uErr == nil
}

func (s *Store) transferVerification(o protocol.OutcomeReadRecord, required any) (string, error) {
	if o.Verification.Kind != "deterministic_check" || (o.Result != "success" && o.Result != "failure" && o.Result != "partial") ||
		len(o.Verification.EvidenceIDs) == 0 || len(o.Verification.EvidenceIDs) > 100 || required != int64(len(o.Verification.EvidenceIDs)) {
		return "", nil
	}
	// Every original must still be active and attached to this applied
	// attempt, just as for utility evidence. Check the runner's actual
	// execution and check description separately.
	rows, err := s.currentApplicationEvidence(o.Scope, o.TargetID, o.Verification.EvidenceIDs)
	if err != nil || len(rows) != len(o.Verification.EvidenceIDs) {
		return "", err
	}
	for _, row := range rows {
		raw, ok := row[2].(string)
		var receipt protocol.CheckReceipt
		if row[1] == "tool_result" && ok && len(raw) <= protocol.MaxLearningBytes && json.Unmarshal([]byte(raw), &receipt) == nil &&
			receipt.ExecutionID == o.ExecutionID && receipt.CheckDescription == o.Verification.CheckDescription && strings.TrimSpace(receipt.ArtifactRef) != "" {
			return o.Result, nil
		}
	}
	return "", nil
}

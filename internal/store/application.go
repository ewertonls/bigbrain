package store

import (
	"errors"
	"fmt"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// The caller's stable ID is private to its project. Prefixing the scope's
// length makes the physical primary key unambiguous for opaque caller IDs.
func applicationKey(scope, id string) string {
	return fmt.Sprintf("%d:%s%s", len(scope), scope, id)
}

func (s *Store) RecordApplication(request protocol.ApplicationRecordRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("application-record-v1", r.Scope, r.Key, "", body, func(id string) error {
		owner, err := s.query(`MATCH (a:LearningAttempt {scope:$scope,id:$attempt,experience_id:$episode}),
(e:LearningExperience {scope:$scope,id:$episode}),(m:Memory {scope:$scope,id:$episode,status:'active'})
RETURN a.id;`, map[string]any{"scope": r.Scope, "attempt": r.AttemptID, "episode": r.ExperienceID})
		if err != nil {
			return err
		}
		if len(owner) != 1 {
			return protocol.NewError("NOT_FOUND", "The attempt is unavailable in the selected experience.")
		}
		// A receipt records which revision was actually exposed or used. A
		// later revision or retracted support does not rewrite that fact.
		k, err := s.ReadKnowledge(protocol.KnowledgeReadRequest{Scope: r.Scope, KnowledgeID: r.KnowledgeID, Revision: &r.KnowledgeRevision})
		if err != nil {
			return err
		}
		if k.Revision.Kind != "knowledge_revision" || k.Review == nil {
			return protocol.NewError("REVIEW_REQUIRED", "An application must cite a reviewed knowledge revision.")
		}
		pk := applicationKey(r.Scope, r.ApplicationID)
		rows, err := s.query(`MATCH (a:LearningApplication {id:$pk,scope:$scope,application_id:$app})
OPTIONAL MATCH (e:LearningApplicationEvent {scope:$scope,application_id:$app}) WHERE e.id=a.current_event_id
RETURN a.experience_id,a.attempt_id,a.knowledge_id,a.knowledge_revision,a.current_event_id,e.state;`,
			map[string]any{"pk": pk, "scope": r.Scope, "app": r.ApplicationID})
		if err != nil {
			return err
		}
		if err := s.checkApplicationTransition(r, rows); err != nil {
			return err
		}
		payload, err := protocol.CanonicalLearningJSON(r.Record(id))
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			_, err = s.query(`CREATE (:LearningApplication {id:$pk,scope:$scope,application_id:$app,
experience_id:$experience,attempt_id:$attempt,knowledge_id:$knowledge,knowledge_revision:$revision});`,
				map[string]any{"pk": pk, "scope": r.Scope, "app": r.ApplicationID, "experience": r.ExperienceID, "attempt": r.AttemptID, "knowledge": r.KnowledgeID, "revision": r.KnowledgeRevision})
			if err != nil {
				return err
			}
		}
		_, err = s.query(`MATCH (a:LearningApplication {id:$pk,scope:$scope}) SET a.current_event_id=$id
CREATE (:LearningApplicationEvent {id:$id,scope:$scope,application_id:$app,previous_event_id:$previous,state:$state,payload:$payload,recorded_at:$at});`,
			map[string]any{"pk": pk, "id": id, "scope": r.Scope, "app": r.ApplicationID, "previous": stringParameter(r.PreviousEventID), "state": r.State, "payload": string(payload), "at": time.Now().UTC().Format(time.RFC3339Nano)})
		return err
	})
}

func (s *Store) checkApplicationTransition(r protocol.ApplicationRecordRequest, current [][]any) error {
	if r.PreviousEventID != nil {
		points, err := s.query("MATCH (e:LearningApplicationEvent {id:$previous,scope:$scope}) RETURN e.id;", map[string]any{"previous": *r.PreviousEventID, "scope": r.Scope})
		if err != nil {
			return err
		}
		if len(points) == 0 {
			return protocol.NewError("NOT_FOUND", "The previous application event is unavailable in the selected project.")
		}
	}
	if len(current) == 0 && r.PreviousEventID == nil {
		return nil
	}
	if len(current) == 0 || current[0][4] != stringParameter(r.PreviousEventID) {
		return protocol.NewError("STALE_REVISION", "The previous event is not the current event for this application.")
	}
	row := current[0]
	if row[5] == nil {
		return errors.New("invalid stored application head")
	}
	if row[0] != r.ExperienceID || row[1] != r.AttemptID || row[2] != r.KnowledgeID || row[3] != r.KnowledgeRevision {
		return protocol.NewError("INVALID_REQUEST", "An application keeps its original experience, attempt and exact knowledge revision.")
	}
	if row[5] != "seen" || r.State == "seen" {
		return protocol.NewError("INVALID_REQUEST", "Only a seen application can transition to applied or skipped.")
	}
	return nil
}

// Check the participant, its current event and its owning attempt within a
// single project. The public stable ID is separate from every transition ID.
const applicationAssessmentOwner = `MATCH (app:LearningApplication {scope:$scope,application_id:$target}),
(event:LearningApplicationEvent {scope:$scope,application_id:$target}),
(a:LearningAttempt {scope:$scope}), (episode:LearningExperience {scope:$scope}), (m:Memory {scope:$scope,status:'active'})
WHERE event.id=app.current_event_id AND a.id=app.attempt_id AND a.experience_id=app.experience_id
AND episode.id=app.experience_id AND m.id=episode.id `

func (s *Store) checkApplicationAssessment(r protocol.OutcomeAssessRequest) error {
	rows, err := s.query(applicationAssessmentOwner+"RETURN event.state;", map[string]any{"scope": r.Scope, "target": r.TargetID})
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return protocol.NewError("NOT_FOUND", "Target unavailable in the selected project.")
	}
	if rows[0][0] != "applied" && (r.Utility != "unknown" || r.Result == "success" || r.Result == "failure" || r.Result == "partial") {
		return protocol.NewError("INVALID_REQUEST", "Record an actual application before attributing use or an execution result to the guidance.")
	}
	if r.Utility == "unknown" {
		return nil
	}
	proved, err := s.applicationUtilitySupported(r.Scope, r.TargetID, r.UtilityEvidenceIDs)
	if err != nil {
		return err
	}
	if !proved {
		return protocol.NewError("INVALID_REQUEST", "Every utility citation must belong to the applied attempt and include an observed user or tool report.")
	}
	return nil
}

func (s *Store) applicationUtilitySupported(scope, applicationID string, ids []string) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	// A later observation can name the actual attempt ID as its correlation
	// group. Requiring the full cited set prevents a surviving fragment from
	// maintaining an otherwise stale assessment.
	rows, err := s.query(originalEvidence+` AND e.memory_type <> 'lesson'
AND NOT EXISTS {MATCH (anchor:LearningExperience {scope:$scope}) WHERE anchor.id=e.id}
WITH e `+applicationAssessmentOwner+`AND event.state='applied' AND (e.id IN a.evidence_ids OR e.evidence_group_id=a.id)
RETURN DISTINCT e.id,e.evidence_origin;`, map[string]any{"scope": scope, "target": applicationID, "ids": ids})
	if err != nil || len(rows) != len(ids) {
		return false, err
	}
	for _, row := range rows {
		if row[1] == "user_statement" || row[1] == "tool_result" {
			return true, nil
		}
	}
	return false, nil
}

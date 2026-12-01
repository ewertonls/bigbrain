package store

import (
	"encoding/json"
	"errors"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) ReadApplication(r protocol.ApplicationReadRequest) (protocol.ApplicationReadResult, error) {
	var result protocol.ApplicationReadResult
	if err := r.Validate(); err != nil {
		return result, err
	}
	missing := protocol.NewError("NOT_FOUND", "Application or event unavailable in the selected project.")
	appID := r.ApplicationID
	if r.EventID != "" {
		rows, err := s.query("MATCH (ev:LearningApplicationEvent {id:$id,scope:$scope}) RETURN ev.application_id;",
			map[string]any{"id": r.EventID, "scope": r.Scope})
		if err != nil {
			return result, err
		}
		if len(rows) == 0 {
			return result, missing
		}
		var ok bool
		if appID, ok = rows[0][0].(string); !ok {
			return result, errors.New("invalid stored application identity")
		}
	}
	// Resolve each table through its primary key. An application has at
	// most one predecessor, regardless of the size of its owning episode.
	rows, err := s.query(`MATCH (a:LearningApplication {id:$key,scope:$scope,application_id:$app})
RETURN a.experience_id,a.attempt_id,a.knowledge_id,a.knowledge_revision,a.current_event_id,coalesce(a.knowledge_scope,a.scope);`,
		map[string]any{"scope": r.Scope, "key": applicationKey(r.Scope, appID), "app": appID})
	if err != nil {
		return result, err
	}
	if len(rows) == 0 {
		return result, missing
	}
	owner := rows[0]
	params := map[string]any{"scope": r.Scope, "app": appID, "episode": owner[0], "attempt": owner[1], "head": owner[4]}
	rows, err = s.query(`MATCH (:LearningExperience {id:$episode,scope:$scope}), (:Memory {id:$episode,scope:$scope}),
(:LearningAttempt {id:$attempt,scope:$scope,experience_id:$episode}),
(ev:LearningApplicationEvent {id:$head,scope:$scope,application_id:$app}) RETURN ev.id,ev.payload,ev.previous_event_id;`, params)
	if err != nil {
		return result, err
	}
	if len(rows) == 0 {
		return result, missing
	}
	head := rows[0]
	if prev := head[2]; prev != nil && (r.EventID == "" || r.EventID == prev) {
		before, err := s.query(`MATCH (ev:LearningApplicationEvent {id:$prev,scope:$scope,application_id:$app})
RETURN ev.id,ev.payload,ev.previous_event_id;`, map[string]any{"prev": prev, "scope": r.Scope, "app": appID})
		if err != nil {
			return result, err
		}
		if len(before) == 0 || before[0][2] != nil {
			return result, errors.New("invalid application event predecessor")
		}
		rows = append(before, head)
	}
	for _, event := range rows {
		if r.EventID != "" && r.EventID != event[0] {
			continue
		}
		raw, ok := event[1].(string)
		if !ok {
			return result, errors.New("invalid stored application event")
		}
		var record protocol.ApplicationReadRecord
		if err := json.Unmarshal([]byte(raw), &record.ApplicationRecord); err != nil {
			return result, err
		}
		knowledgeScope := record.KnowledgeScope
		switch knowledgeScope {
		case "":
			knowledgeScope = r.Scope
		case "global":
		default:
			return result, errors.New("invalid stored knowledge scope")
		}
		if knowledgeScope != owner[5] || record.ID != event[0] || record.Scope != r.Scope || record.ApplicationID != appID || stringParameter(record.PreviousEventID) != event[2] ||
			record.ExperienceID != owner[0] || record.AttemptID != owner[1] || record.KnowledgeID != owner[2] || record.KnowledgeRevision != owner[3] {
			return result, errors.New("invalid stored application event ownership")
		}
		record.Current = record.ID == owner[4]
		result.Events = append(result.Events, record)
	}
	if len(result.Events) == 0 {
		return result, missing
	}
	return result, nil
}

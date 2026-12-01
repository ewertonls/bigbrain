package store

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) ListExperiences(r protocol.ExperienceListRequest) (protocol.ExperienceListResult, error) {
	result := protocol.ExperienceListResult{Experiences: []protocol.ExperienceSummary{}}
	if err := r.Validate(); err != nil {
		return result, err
	}
	limit := r.Limit
	if limit == 0 {
		limit = protocol.DefaultQueryLimit
	}
	stamp, after, _ := r.Position()
	used := 0
	// The server clock records UTC. Dropping the trailing Z makes a whole
	// second sort before its fractional suffix, as required by RFC3339Nano.
	for {
		batch := min(8, limit-len(result.Experiences)+1)
		rows, err := s.query(`MATCH (e:LearningExperience{scope:$scope}),(m:Memory{scope:$scope})
WHERE m.id=e.id WITH e,replace(e.recorded_at,'Z','') AS position
WHERE $stamp='' OR position<$stamp OR (position=$stamp AND e.id>$after)
RETURN CASE WHEN size(e.id)<=256 THEN e.id ELSE NULL END,
CASE WHEN size(e.task_id)<=256 THEN e.task_id ELSE NULL END,
CASE WHEN size(e.recorded_at)<=40 THEN e.recorded_at ELSE NULL END,
CASE WHEN size(e.payload)<=65536 THEN e.payload ELSE NULL END
ORDER BY position DESC,e.id LIMIT $batch;`, map[string]any{"scope": r.Scope, "stamp": strings.TrimSuffix(stamp, "Z"), "after": after, "batch": int64(batch)})
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			if len(result.Experiences) == limit {
				result.NextCursor = protocol.ExperienceListCursor(r.Scope, stamp, after)
				return result, nil
			}
			var item struct {
				protocol.ExperienceSummary
				Scope   string `json:"scope"`
				Kind    string `json:"kind"`
				Version int    `json:"contract_version"`
			}
			payload, ok := row[3].(string)
			recorded, _ := row[2].(string)
			t, err := time.Parse(time.RFC3339Nano, recorded)
			if !ok || len(payload) > protocol.MaxLearningBytes || json.Unmarshal([]byte(payload), &item) != nil ||
				item.Kind != "experience" || item.Version != 1 || item.Scope != r.Scope || item.ID != row[0] || item.TaskID != row[1] ||
				item.ExperienceSummary.Validate() != nil || err != nil || t.UTC().Format(time.RFC3339Nano) != recorded {
				return result, errors.New("invalid stored experience listing")
			}
			raw, err := json.Marshal(item.ExperienceSummary)
			if err != nil {
				return result, err
			}
			// Leave space for the response envelope, separators and cursor.
			if used+len(raw) > protocol.MaxLearningResponseBytes-2048 {
				result.NextCursor = protocol.ExperienceListCursor(r.Scope, stamp, after)
				return result, nil
			}
			result.Experiences = append(result.Experiences, item.ExperienceSummary)
			used += len(raw) + 1
			stamp, after = recorded, item.ID
		}
		if len(rows) < batch {
			return result, nil
		}
	}
}

const inspectCandidateLimit = 32

func (s *Store) InspectExperience(r protocol.ExperienceReadRequest) (protocol.ExperienceInspectResult, error) {
	var result protocol.ExperienceInspectResult
	base, err := s.experienceBase(r)
	if err != nil {
		return result, err
	}
	result.ExperienceReadResult = base
	result.Candidates = []protocol.ExperienceCandidate{}
	rows, err := s.query(`MATCH(p:Memory{scope:$scope,memory_type:'lesson_proposal',proposal_origin:'structured',candidate_experience_id:$id})
RETURN CASE WHEN size(p.id)<=256 THEN p.id ELSE NULL END ORDER BY p.id LIMIT $limit;`,
		map[string]any{"scope": r.Scope, "id": r.ID, "limit": int64(inspectCandidateLimit + 1)})
	if err != nil {
		return result, err
	}
	candidateBytes := 0
	for _, row := range rows {
		if len(result.Candidates) == inspectCandidateLimit {
			result.CandidatesTruncated = true
			break
		}
		id, ok := row[0].(string)
		if !ok || id == "" || len(id) > 256 {
			return result, errors.New("invalid stored candidate ID")
		}
		c, err := s.candidateHistory(r.Scope, id, false)
		if err != nil {
			return result, err
		}
		if c.ExperienceID == nil || *c.ExperienceID != r.ID {
			return result, errors.New("invalid stored candidate experience")
		}
		item := protocol.ExperienceCandidate{ID: id, Status: c.Lifecycle, Statement: c.Statement}
		if c.Status != "active" {
			item.Status = "unknown"
			if c.Status == "invalidated" {
				item.Status = "invalidated"
			}
		} else if c.Lifecycle == "qualified" {
			item.Status = "unknown"
			ref, err := s.inspectCandidateRevision(c)
			if err != nil {
				return result, err
			}
			if ref != nil {
				item.Status, item.KnowledgeID, item.Revision = "qualified", ref.KnowledgeID, ref.ExpectedRevision
			}
		}
		raw, err := json.Marshal(item)
		if err != nil {
			return result, err
		}
		if candidateBytes+len(raw) > protocol.MaxLearningResponseBytes/4 {
			result.CandidatesTruncated = true
			break
		}
		result.Candidates = append(result.Candidates, item)
		candidateBytes += len(raw) + 1
	}
	// All timeline readers keep the same per-record admission logic. Reserve
	// the additional inspection fields only in this negotiated response.
	added := len(`,"candidates":[],"candidates_truncated":false`) + candidateBytes
	err = s.loadEpisodeHistory(r, &result.ExperienceReadResult, false, protocol.MaxLearningResponseBytes-added)
	return result, err
}

// Only link the exact acceptance which advanced this candidate's own review
// chain. A later restore can reuse the proposal without changing that chain.
func (s *Store) inspectCandidateRevision(c *protocol.CandidateHistory) (*protocol.KnowledgeBase, error) {
	if len(c.Reviews) != 1 || c.Reviews[0].Decision != "accept" || c.Reviews[0].ProposalID != c.ID || c.Reviews[0].SourceSnapshot != c.SourceSnapshot {
		return nil, nil
	}
	rows, err := s.query(`MATCH(v:LearningRevision{scope:$scope,id:$id}),(h:LearningHead{scope:$scope})
WHERE h.knowledge_id=v.knowledge_id AND v.revision>=1 AND
((h.revision=v.revision AND v.lifecycle='qualified') OR (h.revision>v.revision AND v.lifecycle='superseded'))
RETURN CASE WHEN size(v.knowledge_id)<=256 THEN v.knowledge_id ELSE NULL END,v.revision,
CASE WHEN size(v.payload)<=65536 THEN v.payload ELSE NULL END,v.required_support,coalesce(v.is_procedure,false) LIMIT 2;`,
		map[string]any{"scope": c.Scope, "id": c.Reviews[0].ID})
	if err != nil || len(rows) != 1 {
		return nil, err
	}
	row := rows[0]
	family, ok := row[0].(string)
	ordinal, valid := row[1].(int64)
	if !ok || !valid || family == "" || len(family) > 256 {
		return nil, nil
	}
	if c.Base == nil && ordinal != 1 || c.Base != nil && (c.Base.KnowledgeID != family || c.Base.ExpectedRevision != ordinal-1) {
		return nil, nil
	}
	k, err := s.adviceKnowledge(adviceCandidate{id: c.Reviews[0].ID, family: family, scope: c.Scope, ordinal: ordinal, payload: row[2], required: row[3], isProcedure: row[4] == true})
	if err != nil || k.Review == nil {
		return nil, err
	}
	if !reflect.DeepEqual(candidateRevision(c, family, ordinal, c.Reviews[0].ReviewAttribution), k.Revision) {
		return nil, nil
	}
	return &protocol.KnowledgeBase{KnowledgeID: family, ExpectedRevision: ordinal}, nil
}

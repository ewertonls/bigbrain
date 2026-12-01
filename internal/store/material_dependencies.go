package store

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

type materialAssessment struct {
	id                    string
	verification, utility any // nil marks a dimension outside the approved citations.
}

var errUnknownMaterial = errors.New("the review's material dependencies cannot be reconstructed")

// A revision depends on the effective judgments for this episode which used
// one of its cited originals. Keep the verification and utility proof sets
// separate; an unrelated utility observation cannot invalidate verification.
func (s *Store) materialAssessments(c *protocol.CandidateHistory, approvedAt string) ([]materialAssessment, error) {
	if c.ExperienceID == nil {
		return nil, errUnknownMaterial
	}
	cited := make(map[string]bool)
	for _, id := range slices.Concat(c.SupportingEvidenceIDs, c.ContraryEvidenceIDs) {
		cited[id] = true
	}
	var approval time.Time
	var err error
	if approvedAt != "" {
		approval, err = time.Parse(time.RFC3339Nano, approvedAt)
		if err != nil {
			return nil, errUnknownMaterial
		}
	}
	query := episodeOutcomes + " WITH o "
	if approval.IsZero() {
		query += "WHERE NOT EXISTS {MATCH (n:LearningOutcome {scope:$scope}) WHERE n.supersedes_assessment_id=o.id} "
	}
	query += `OPTIONAL MATCH (n:LearningOutcome {scope:$scope}) WHERE n.supersedes_assessment_id=o.id
RETURN o.id,o.verification_evidence_ids,o.utility_evidence_ids,o.recorded_at,n.id,n.recorded_at ORDER BY o.id`
	var material []materialAssessment
	err = s.scanEpisodeRows(query, map[string]any{"scope": c.Scope, "id": *c.ExperienceID}, func(row []any) (bool, error) {
		id, ok := row[0].(string)
		if !ok {
			return false, errUnknownMaterial
		}
		v, err := storedEvidenceIDs(row[1])
		if err != nil {
			return false, errUnknownMaterial
		}
		u, err := storedEvidenceIDs(row[2])
		if err != nil {
			return false, errUnknownMaterial
		}
		overlaps := func(id string) bool { return cited[id] }
		a := materialAssessment{id: id}
		if slices.ContainsFunc(v, overlaps) {
			a.verification = int64(len(v))
		}
		if slices.ContainsFunc(u, overlaps) {
			a.utility = int64(len(u))
		}
		if a.verification == nil && a.utility == nil {
			return true, nil
		}
		if !approval.IsZero() {
			created, err := recordedRelativeToReview(row[3], approval)
			if err != nil || created > 0 {
				return err == nil, err
			}
			if row[4] != nil {
				corrected, err := recordedRelativeToReview(row[5], approval)
				if err != nil || corrected < 0 {
					return err == nil, err
				}
			}
		}
		intact, err := s.assessmentEvidenceIntact(c.Scope, a, v, u)
		if err != nil {
			return false, err
		}
		if !intact {
			return false, errUnknownMaterial
		}
		material = append(material, a)
		return true, nil
	})
	return material, err
}

// Only server commit times determine whether a historical review could
// see a judgment or its correction. A tie leaves their ordering unknown.
func recordedRelativeToReview(value any, approval time.Time) (int, error) {
	raw, _ := value.(string)
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil || t.Equal(approval) {
		return 0, errUnknownMaterial
	}
	return t.Compare(approval), nil
}

// A proof dimension with an original cardinality survives erasure intact if
// every entry remains. Older rows without that cardinality can still be
// authenticated by rebuilding the committed request from both surviving lists.
func (s *Store) assessmentEvidenceIntact(scope string, assessment materialAssessment, verification, utility []string) (bool, error) {
	rows, err := s.query(`MATCH (o:LearningOutcome {scope:$scope,id:$id}), (r:Receipt {operation:'outcome-assess-v1',scope:$scope,result_id:$id,deleted:false})
RETURN o.payload,r.key,r.fingerprint,o.original_verification_evidence_count,o.original_utility_evidence_count LIMIT 2;`, map[string]any{"id": assessment.id, "scope": scope})
	if err != nil || len(rows) != 1 {
		return false, err
	}
	rebuild := false
	for i, selected := range []any{assessment.verification, assessment.utility} {
		if selected == nil {
			continue
		}
		original := rows[0][3+i]
		if original == nil {
			rebuild = true
		} else if original != selected {
			return false, nil
		}
	}
	if !rebuild {
		return true, nil
	}
	payload, ok := rows[0][0].(string)
	var r protocol.OutcomeAssessRequest
	if !ok || json.Unmarshal([]byte(payload), &r) != nil || r.Scope != scope {
		return false, nil
	}
	r.Key, _ = rows[0][1].(string)
	r.Verification.EvidenceIDs, r.UtilityEvidenceIDs = verification, utility
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return false, nil
	}
	hash, err := writeFingerprint(body)
	return hash == rows[0][2], err
}

func (s *Store) saveMaterialDependencies(c *protocol.CandidateHistory, id string, assessments []materialAssessment, complete bool) error {
	params := map[string]any{"id": id, "scope": c.Scope, "contrary": c.RequiredContraryCount, "assessments": nil}
	if complete {
		params["assessments"] = int64(len(assessments))
	}
	if _, err := s.query(`MATCH(v:LearningRevision{id:$id,scope:$scope}) SET v.required_contrary=$contrary,v.required_assessments=$assessments;`, params); err != nil {
		return err
	}
	if len(c.ContraryEvidenceIDs) > 0 {
		if _, err := s.query(`MATCH(v:LearningRevision{id:$id,scope:$scope}), (m:Memory{scope:$scope}) WHERE m.id IN $ids
CREATE (v)-[:LearningCounterevidence {scope:$scope}]->(m);`, map[string]any{"id": id, "scope": c.Scope, "ids": c.ContraryEvidenceIDs}); err != nil {
			return err
		}
	}
	for _, a := range assessments {
		if _, err := s.query(`MATCH(v:LearningRevision{id:$id,scope:$scope}),(o:LearningOutcome{id:$outcome,scope:$scope})
CREATE(v)-[:LearningAssessmentSupport{scope:$scope,verification_count:$verification,utility_count:$utility}]->(o);`,
			map[string]any{"id": id, "scope": c.Scope, "outcome": a.id, "verification": a.verification, "utility": a.utility}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) materialAssessmentsCurrent(scope, id string, required int64) (bool, error) {
	var seen int64
	var previous string
	live := true
	err := s.scanEpisodeRows(`MATCH(v:LearningRevision{scope:$scope,id:$id})-[a:LearningAssessmentSupport{scope:$scope}]->(o:LearningOutcome{scope:$scope})
RETURN o.id,a.verification_count,a.utility_count,o.verification_evidence_ids,o.utility_evidence_ids,
EXISTS {MATCH (n:LearningOutcome{scope:$scope}) WHERE n.supersedes_assessment_id=o.id} AS corrected ORDER BY o.id`, map[string]any{"id": id, "scope": scope}, func(row []any) (bool, error) {
		seen++
		current, _ := row[0].(string)
		if current == previous || seen > required || row[5] != false || row[1] == nil && row[2] == nil {
			live = false
			return false, nil
		}
		previous = current
		for _, i := range []int{1, 2} {
			if row[i] == nil {
				continue
			}
			count, ok := row[i].(int64)
			ids, err := storedEvidenceIDs(row[i+2])
			if !ok || err != nil || count < 1 || int64(len(ids)) != count {
				live = false
				return false, nil
			}
			rows, err := s.query(originalEvidence+` AND e.memory_type<>'lesson' AND NOT EXISTS {MATCH (ep:LearningExperience{scope:$scope}) WHERE ep.id=e.id}
RETURN count(DISTINCT e.id);`, map[string]any{"scope": scope, "ids": ids})
			if err != nil {
				return false, err
			}
			if len(rows) != 1 || rows[0][0] != count {
				live = false
				return false, nil
			}
		}
		return true, nil
	})
	return live && seen == required, err
}

// Recover only physical, receipted local approvals for which the original
// proposal and source episode survive. Missing provenance stays unknown.
func (s *Store) backfillMaterialDependencies() error {
	cursor := ""
	for {
		rows, err := s.query(`MATCH(v:LearningRevision),(r:LearningReview{decision:'accept'}),(p:Memory{memory_type:'lesson_proposal',proposal_origin:'structured'})
WHERE v.id>$cursor AND v.scope<>'global' AND v.required_contrary IS NULL AND v.required_assessments IS NULL AND r.id=v.id AND r.scope=v.scope AND p.scope=v.scope AND r.proposal_id=p.id
AND EXISTS {MATCH (w:Receipt{operation:'learning-submit-v1',deleted:false}) WHERE w.result_id=p.id AND w.scope=p.scope}
AND EXISTS {MATCH (w:Receipt{deleted:false}) WHERE w.result_id=v.id AND w.scope=v.scope AND w.operation IN ['knowledge-qualify-v1','knowledge-revise-v1']}
RETURN v.id,v.scope,v.knowledge_id,v.revision,v.payload,p.id,p.candidate_experience_id,p.candidate_support_count,p.candidate_contrary_count,r.recorded_at
ORDER BY v.id LIMIT 32;`, map[string]any{"cursor": cursor})
		if err != nil {
			return err
		}
		for _, row := range rows {
			cursor = row[0].(string)
			scope, _ := row[1].(string)
			family, _ := row[2].(string)
			ordinal, _ := row[3].(int64)
			if _, ok := decodeAdviceRevision(row[4], family, scope, ordinal); !ok {
				continue
			}
			proposal, _ := row[5].(string)
			episode, _ := row[6].(string)
			support, ok := row[7].(int64)
			contrary, valid := row[8].(int64)
			approvedAt, _ := row[9].(string)
			if !ok || !valid || support < 1 || support > 100 || contrary < 0 || contrary > 100 || approvedAt == "" {
				continue
			}
			c := protocol.CandidateHistory{ExperienceID: &episode, RequiredSupportCount: support, RequiredContraryCount: contrary}
			c.Scope = scope
			var more bool
			c.SupportingEvidenceIDs, more, err = s.proposalEvidenceIDs(scope, proposal, "derived_from")
			if err != nil {
				return err
			}
			if more {
				continue
			}
			c.ContraryEvidenceIDs, more, err = s.proposalEvidenceIDs(scope, proposal, "contrary_evidence")
			if err != nil {
				return err
			}
			if more {
				continue
			}
			exists, err := s.query(`MATCH(e:LearningExperience{scope:$scope,id:$episode}) RETURN e.id;`, map[string]any{"scope": scope, "episode": episode})
			if err != nil {
				return err
			}
			var assessments []materialAssessment
			complete := len(exists) == 1 && int64(len(c.SupportingEvidenceIDs)) == support && int64(len(c.ContraryEvidenceIDs)) == contrary
			if complete {
				assessments, err = s.materialAssessments(&c, approvedAt)
				if errors.Is(err, errUnknownMaterial) {
					complete = false
				} else if err != nil {
					return err
				}
			}
			if err := s.saveMaterialDependencies(&c, cursor, assessments, complete); err != nil {
				return err
			}

		}
		if len(rows) < 32 {
			return nil
		}
	}
}

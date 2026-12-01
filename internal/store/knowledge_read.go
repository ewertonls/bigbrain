package store

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Proposal and predecessor IDs are owned by the graph, independently of the
// attributed decision. Erasing a proposal can redact both references.
func (s *Store) qualificationReview(scope, id string) (*protocol.QualificationReview, int, error) {
	rows, err := s.query(`MATCH (r:LearningReview {scope:$scope,id:$id}) RETURN r.payload,r.proposal_id,r.previous_id,r.decision;`,
		map[string]any{"scope": scope, "id": id})
	if err != nil || len(rows) == 0 {
		return nil, 0, err
	}
	r := rows[0]
	data, ok := r[0].(string)
	if !ok {
		return nil, 0, errors.New("invalid qualification review payload")
	}
	var review protocol.QualificationReview
	if err := json.Unmarshal([]byte(data), &review); err != nil {
		return nil, 0, err
	}
	if review.ID != id || review.Scope != scope || review.Decision != r[3] {
		return nil, 0, errors.New("invalid qualification review identity")
	}
	review.ProposalID, _ = r[1].(string)
	review.ExpectedReviewID = nil
	if prev, ok := r[2].(string); ok {
		review.ExpectedReviewID = &prev
	}
	return &review, len(data) + len(review.ProposalID) + len(id), nil
}

func (s *Store) readCandidateReviews(candidate *protocol.CandidateHistory, head string, allReviews bool) error {
	// Walk backward from the authoritative head. Clock ties cannot reorder
	// decisions, and a partial history always includes the effective state.
	seen := map[string]bool{}
	remaining := protocol.MaxLearningResponseBytes / 2
	for head != "" {
		if seen[head] {
			return errors.New("cyclic candidate review history")
		}
		review, size, err := s.qualificationReview(candidate.Scope, head)
		if err != nil {
			return err
		}
		if review == nil || review.ProposalID != candidate.ID {
			return errors.New("broken candidate review chain")
		}
		if len(seen) > 0 && (len(seen) >= 100 || size > remaining) {
			candidate.ReviewsTruncated = true
			break
		}
		if len(seen) == 0 {
			switch review.Decision {
			case "accept":
				candidate.Lifecycle = "qualified"
			case "reject":
				candidate.Lifecycle = "rejected"
			case "narrow":
				candidate.Lifecycle = "needs_revision"
			case "dispute":
				candidate.Lifecycle = "disputed"
			default:
				return errors.New("unknown candidate review decision")
			}
		}
		candidate.Reviews = append(candidate.Reviews, *review)
		seen[head] = true
		remaining -= size
		if !allReviews || review.ExpectedReviewID == nil {
			break
		}
		head = *review.ExpectedReviewID
	}
	slices.Reverse(candidate.Reviews)
	return nil
}

func (s *Store) ReadKnowledge(r protocol.KnowledgeReadRequest) (protocol.KnowledgeReadResult, error) {
	var result protocol.KnowledgeReadResult
	if err := r.Validate(); err != nil {
		return result, err
	}
	params := scopeParameters(r.Scope, r.IncludeGlobal)
	params["id"] = r.KnowledgeID
	rows, err := s.query(`MATCH (h:LearningHead {knowledge_id:$id}) WHERE h.scope IN [$scope,$extraScope] RETURN h.scope,h.revision;`, params)
	if err != nil {
		return result, err
	}
	if len(rows) != 1 {
		return result, missingBundleBase()
	}
	scope, ok := rows[0][0].(string)
	ordinal, valid := rows[0][1].(int64)
	if !ok || !valid {
		return result, errors.New("invalid knowledge head")
	}
	if r.Revision != nil {
		ordinal = *r.Revision
	}
	params = map[string]any{"scope": scope, "id": r.KnowledgeID, "revision": ordinal}
	rows, err = s.query(`MATCH (v:LearningRevision {scope:$scope,knowledge_id:$id,revision:$revision})
OPTIONAL MATCH (a:LearningReview {scope:$scope}) WHERE a.id=v.id
`+publicApprovalMatch+`RETURN v.id,v.lifecycle,CASE WHEN size(v.payload)<=65536 THEN v.payload
 WHEN v.scope='global' AND v.payload IS NOT NULL THEN '' ELSE NULL END,v.required_support,
coalesce(v.is_procedure,false),a.procedure_digest IS NOT NULL`+publicApprovalColumns+` LIMIT 2;`, params)
	if err != nil {
		return result, err
	}
	if len(rows) != 1 {
		return result, missingBundleBase()
	}
	row := rows[0]
	id, okID := row[0].(string)
	lifecycle, okState := row[1].(string)
	data, okData := row[2].(string)
	if !okID || !okState {
		return result, errors.New("invalid stored knowledge revision")
	}
	result = protocol.KnowledgeReadResult{Revision: protocol.KnowledgeRevision{KnowledgeID: r.KnowledgeID, Scope: scope, Revision: ordinal, Lifecycle: lifecycle}, SupportStatus: "unknown"}
	if !okData {
		if row[4] == true || row[5] == true || row[6] == true {
			return result, nil
		}
		return result, errors.New("invalid stored knowledge revision")
	}
	if scope == "global" {
		if row[5] == true {
			return result, nil
		}
		c := adviceCandidate{id: id, family: r.KnowledgeID, scope: scope, ordinal: ordinal, payload: data, required: row[3], isProcedure: row[4] == true, publicApproval: approvalColumns(row[6:])}
		if c.isProcedure || c.publicApproval.present || c.publicApproval.conflicting {
			return publicProcedureRead(c, lifecycle), nil
		}
		return publicKnowledgeRead(data, r.KnowledgeID, ordinal, lifecycle, row[3])
	}
	// A specialized revision needs its exact wire shape, a matching physical
	// marker and a recorded grant for this kind. Never return partial steps.
	if row[4] == true || row[5] == true {
		if row[4] != true || row[5] != true || lifecycle != "qualified" && lifecycle != "superseded" {
			return result, nil
		}
		k, err := s.adviceKnowledge(adviceCandidate{id: id, family: r.KnowledgeID, scope: scope, ordinal: ordinal,
			payload: data, required: row[3], isProcedure: true})
		if err != nil || k.Review == nil {
			return result, err
		}
		result = k
	} else {
		var v protocol.KnowledgeRevision
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			return result, err
		}
		if v.Procedure != nil || v.KnowledgeKind == "procedure" {
			return result, nil
		}
		result.Revision = v
	}
	// Older physical revisions may have only a partial payload. Retain the
	// actual graph identity and lifecycle, without adding a grant or evidence.
	result.Revision.KnowledgeID, result.Revision.Revision = r.KnowledgeID, ordinal
	result.Revision.Scope, result.Revision.Lifecycle = scope, lifecycle
	review, _, err := s.qualificationReview(scope, id)
	if err != nil || review == nil {
		return result, err
	}
	if review.Decision != "accept" {
		return result, errors.New("invalid approval attached to knowledge revision")
	}
	result.Review, err = json.Marshal(review)
	if err != nil {
		return result, err
	}
	if result.Revision.Procedure == nil {
		result.SupportStatus, err = s.revisionSupportStatus(scope, id, row[3])
	}
	return result, err
}

// Join public approvals directly by family ID in the same query that selects
// each visible revision. No publication provenance is needed for a read.
const publicApprovalMatch = ` OPTIONAL MATCH (pub:LearningPublicApproval) WHERE v.scope='global' AND pub.id=v.knowledge_id
OPTIONAL MATCH (shadow:LearningReview {scope:'global'}) WHERE v.scope='global' AND shadow.id=v.id AND shadow.procedure_digest IS NOT NULL `
const publicApprovalColumns = ",pub.id IS NOT NULL,CASE WHEN size(pub.payload)<=4096 THEN pub.payload ELSE NULL END,CASE WHEN size(pub.digest)=64 THEN pub.digest ELSE NULL END,shadow.id IS NOT NULL"

type publicProcedureApproval struct {
	present, conflicting bool
	payload, digest      string
}

func approvalColumns(row []any) publicProcedureApproval {
	payload, _ := row[1].(string)
	digest, _ := row[2].(string)
	return publicProcedureApproval{present: row[0] == true, payload: payload, digest: digest, conflicting: row[3] == true}
}

func publicProcedureRead(c adviceCandidate, lifecycle string) protocol.KnowledgeReadResult {
	out := protocol.KnowledgeReadResult{Revision: protocol.KnowledgeRevision{KnowledgeID: c.family, Revision: c.ordinal, Scope: "global", Lifecycle: lifecycle}, SupportStatus: "unknown"}
	if !c.publicApproval.present || c.publicApproval.conflicting || !c.isProcedure || c.id != c.family || c.ordinal != 1 || c.required != int64(0) || lifecycle != "qualified" {
		return out
	}
	v, ok := decodeAdviceRevision(c.payload, c.family, "global", c.ordinal)
	if !ok || v.Procedure == nil || v.KnowledgeKind != "procedure" {
		return out
	}
	raw := c.publicApproval.payload
	var grant protocol.ReviewAttribution
	if protocol.DecodeLearningRequest(strings.NewReader(raw), &grant) != nil || grant != v.Review {
		return out
	}
	digest, err := procedureReviewDigest(v, grant)
	if err != nil || digest != c.publicApproval.digest {
		return out
	}
	out.Revision, out.Review, out.SupportStatus = v, json.RawMessage(raw), "current"
	return out
}

// Public reads never traverse the origin. An incomplete historical record may
// show its explicitly public text, citation and reviewer. Conditions contain
// arbitrary JSON until validated, so only return them from a complete revision.
func publicKnowledgeRead(data, family string, ordinal int64, lifecycle string, required any) (protocol.KnowledgeReadResult, error) {
	result := protocol.KnowledgeReadResult{Revision: protocol.KnowledgeRevision{
		KnowledgeID: family, Scope: "global", Revision: ordinal, Lifecycle: lifecycle,
	}, SupportStatus: "unknown"}
	var v protocol.KnowledgeRevision
	if len(data) > protocol.MaxLearningBytes || json.Unmarshal([]byte(data), &v) != nil ||
		v.Scope != "global" || v.KnowledgeID != family || v.Revision != ordinal || v.RevertRevision != nil ||
		v.ContractVersion != 1 || v.Kind != "knowledge_revision" || v.Lifecycle != "qualified" || required != int64(0) {
		return result, nil
	}
	if _, err := v.Review.Canonical(); err != nil {
		return result, nil
	}
	if v.Procedure != nil || v.KnowledgeKind != "lesson" && v.KnowledgeKind != "warning" {
		return result, nil
	}
	if v.ValidateAdviceContent() == nil {
		result.Revision = v
		result.Revision.Lifecycle = lifecycle
		result.SupportStatus = "current"
	} else {
		result.Revision.ContractVersion, result.Revision.Kind, result.Revision.KnowledgeKind = v.ContractVersion, v.Kind, v.KnowledgeKind
		result.Revision.Statement, result.Revision.ApprovedSource, result.Revision.Review = v.Statement, v.ApprovedSource, v.Review
	}
	review, err := json.Marshal(v.Review)
	result.Review = review
	return result, err
}

// Each local review retains the required cardinalities. Detached edges and
// redacted proof lists cannot make the surviving subset look complete.
func (s *Store) revisionSupportStatus(scope, id string, count any) (string, error) {
	params := map[string]any{"scope": scope, "id": id}
	rows, err := s.query(`MATCH (v:LearningRevision {scope:$scope,id:$id})
RETURN v.required_contrary,v.required_assessments,v.material_stale;`, params)
	if err != nil || len(rows) != 1 {
		return "unknown", err
	}
	if rows[0][2] == true {
		return "stale", nil
	}
	status := "current"
	for _, side := range []struct {
		edge    string
		count   any
		minimum int64
	}{{"LearningSupport", count, 1}, {"LearningCounterevidence", rows[0][0], 0}} {
		required, ok := side.count.(int64)
		if !ok || required < side.minimum {
			status = "unknown"
			continue
		}
		matches, err := s.query(`MATCH (v:LearningRevision {id:$id,scope:$scope})-[:`+side.edge+` {scope:$scope}]->(m:Memory {scope:$scope})
OPTIONAL MATCH (ep:LearningExperience {scope:$scope}) WHERE ep.id=m.id
RETURN count(DISTINCT m.id),count(DISTINCT CASE WHEN ep.id IS NULL AND m.status='active' AND NOT (m.memory_type IN ['lesson','lesson_proposal','reconciliation']) THEN m.id ELSE NULL END);`, params)
		if err != nil {
			return "unknown", err
		}
		if len(matches) != 1 || matches[0][0] != required || matches[0][1] != required {
			return "stale", nil
		}
	}
	required, ok := rows[0][1].(int64)
	if !ok || required < 0 {
		return "unknown", nil
	}
	supported, err := s.materialAssessmentsCurrent(scope, id, required)
	if err != nil || !supported {
		return "stale", err
	}
	return status, nil
}

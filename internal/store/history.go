package store

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) History(r protocol.HistoryRequest) (protocol.HistoryResult, error) {
	var history protocol.HistoryResult
	if err := r.Validate(); err != nil {
		return history, err
	}
	params := scopeParameters(r.Scope, r.IncludeGlobal)
	params["id"] = r.ID
	rows, err := s.query("MATCH (m:Memory {id:$id}) WHERE "+visibleMemory+" RETURN "+memoryColumns+
		`, m.status, [m.invalid_reason, m.invalid_source, m.invalid_at],
		[m.proposal_origin, m.proposal_producer, m.proposal_applies_when, m.proposal_rationale],
		[m.review_outcome, m.review_superseding_side, m.review_applies_when, m.review_rationale, m.review_author];`, params)
	if err != nil {
		return history, err
	}
	if len(rows) == 0 {
		return history, protocol.NewError("NOT_FOUND", "Memory not found in the selected scope.")
	}
	row := rows[0]
	history.Memory, err = decodeMemory(row)
	if err != nil {
		return history, err
	}
	switch history.Memory.Type {
	case "lesson_proposal":
		var proposal protocol.Proposal
		if !readHistoryFields(row[8], &proposal.Origin, &proposal.Producer, &proposal.AppliesWhen, &proposal.Rationale) {
			return history, errors.New("invalid lesson proposal metadata")
		}
		history.Proposal = &proposal
		if proposal.Origin == "structured" {
			history.Candidate, err = s.candidateHistory(r.Scope, r.ID, true)
			if err != nil {
				return history, err
			}
		}
	case "reconciliation":
		var review protocol.Reconciliation
		if !readHistoryFields(row[9], &review.Outcome, &review.SupersedingSide, &review.AppliesWhen, &review.Rationale, &review.Author) {
			return history, errors.New("invalid reconciliation metadata")
		}
		// Exact pairs take their applicability from their endpoints. Every
		// legacy review submitted through reconcile has nonempty prose.
		if review.AppliesWhen == "" {
			if err := s.readRevisionClaims(params, &review); err != nil {
				return history, err
			}
		}
		history.Reconciliation = &review
	}
	history.Status, _ = row[6].(string)
	switch history.Status {
	case "active":
	case "invalidated":
		var invalidation protocol.Invalidation
		if !readHistoryFields(row[7], &invalidation.Reason, &invalidation.Source, &invalidation.At) {
			return history, errors.New("invalid memory history")
		}
		history.Invalidation = &invalidation
	default:
		return history, errors.New("invalid memory status")
	}
	if r.Limit == 0 {
		r.Limit = protocol.DefaultQueryLimit
	}
	edges, err := s.visibleEdges(r, false)
	if err != nil {
		return history, err
	}
	slices.SortFunc(edges, func(a, b protocol.RelatedMemory) int {
		return cmp.Compare(a.Path.RelationshipID, b.Path.RelationshipID)
	})
	history.Related = edges[:min(len(edges), r.Limit)]
	if len(edges) > r.Limit {
		history.NextCursor = history.Related[r.Limit-1].Path.RelationshipID
	}
	return history, nil
}

// Older reconciliation records describe Memory claims through Evidence.
// Their receipts and history are readable even in the original v8 catalog.
func (s *Store) readRevisionClaims(params map[string]any, review *protocol.Reconciliation) error {
	created, err := s.query(`MATCH (r:Receipt {scope:$scope,operation:'knowledge-reconcile-v1',result_id:$id}) RETURN r.key LIMIT 1;`,
		map[string]any{"scope": params["scope"], "id": params["id"]})
	if err != nil || len(created) == 0 {
		return err
	}
	rows, err := s.query(`MATCH (r:Memory {scope:$scope,id:$id})-[edge:LearningClaim {scope:$scope}]->(v:LearningRevision)
WHERE v.scope IN [$scope,$extraScope] RETURN edge.side,v.knowledge_id,v.revision ORDER BY edge.side LIMIT 3;`, params)
	if err != nil || len(rows) != 2 || rows[0][0] != "contrary" || rows[1][0] != "supporting" {
		return err
	}
	var refs [2]protocol.ReconciliationRevision
	for i, row := range rows {
		id, idOK := row[1].(string)
		ordinal, revOK := row[2].(int64)
		if !idOK || !revOK || id == "" || ordinal <= 0 {
			return errors.New("invalid reconciliation revision reference")
		}
		refs[i] = protocol.ReconciliationRevision{KnowledgeID: id, Revision: ordinal}
	}
	review.Contrary, review.Supporting = &refs[0], &refs[1]
	return nil
}

func (s *Store) candidateHistory(scope, id string, allReviews bool) (*protocol.CandidateHistory, error) {
	params := map[string]any{"scope": scope, "id": id}
	rows, err := s.query(`MATCH (p:Memory {scope:$scope,id:$id,memory_type:'lesson_proposal',proposal_origin:'structured'})
OPTIONAL MATCH (e:LearningExperience {scope:$scope}) WHERE e.id=p.candidate_experience_id
OPTIONAL MATCH (receipt:Receipt {scope:$scope,operation:'procedure-submit-v1',deleted:false}) WHERE receipt.result_id=p.id
RETURN CASE WHEN size(p.candidate_payload)<=65536 THEN p.candidate_payload ELSE NULL END,
e.id,p.candidate_support_count,p.candidate_contrary_count,p.status,p.candidate_review_id,
CASE WHEN size(receipt.key)<=256 THEN receipt.key ELSE NULL END,
CASE WHEN size(receipt.fingerprint)=64 THEN receipt.fingerprint ELSE NULL END LIMIT 2;`, params)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, protocol.NewError("NOT_FOUND", "Candidate not found in the selected project.")
	}
	r := rows[0]
	actual := &protocol.CandidateHistory{Lifecycle: "candidate"}
	payload, okPayload := r[0].(string)
	support, okSupport := r[2].(int64)
	contrary, okContrary := r[3].(int64)
	status, okStatus := r[4].(string)
	if !okPayload || !okSupport || !okContrary || !okStatus || support < 1 || support > 100 || contrary < 0 || contrary > 100 {
		return nil, errors.New("invalid stored candidate metadata")
	}
	if err := json.Unmarshal([]byte(payload), &actual.KnowledgeProposalRecord); err != nil {
		return nil, err
	}
	if actual.ID != id || actual.Kind != "knowledge_proposal" || actual.Scope != scope || actual.ContractVersion != 1 {
		return nil, errors.New("invalid stored candidate identity")
	}
	procedure := actual.KnowledgeKind == "procedure"
	if procedure != (actual.Procedure != nil) || procedure != (r[6] != nil) {
		return nil, protocol.NewError("REVIEW_REQUIRED", "The procedure candidate and its submission receipt must agree.")
	}
	if procedure {
		if protocol.DecodeLearningRequest(strings.NewReader(payload), &actual.KnowledgeProposalRecord) != nil || actual.Procedure.Validate() != nil {
			return nil, protocol.NewError("REVIEW_REQUIRED", "The stored procedure must contain complete, validated steps.")
		}
	}
	if episode, ok := r[1].(string); ok {
		actual.ExperienceID = &episode
	}
	actual.Status, actual.RequiredSupportCount, actual.RequiredContraryCount = status, support, contrary
	for _, side := range []struct {
		kind     string
		expected int64
		ids      *[]string
	}{{"derived_from", support, &actual.SupportingEvidenceIDs}, {"contrary_evidence", contrary, &actual.ContraryEvidenceIDs}} {
		ids, overflow, err := s.proposalEvidenceIDs(scope, id, side.kind)
		if err != nil {
			return nil, err
		}
		if overflow || int64(len(ids)) > side.expected {
			return nil, errors.New("stored candidate has unexpected citation edges")
		}
		*side.ids = ids
	}
	if procedure && actual.ExperienceID != nil && int64(len(actual.SupportingEvidenceIDs)) == support && int64(len(actual.ContraryEvidenceIDs)) == contrary {
		// Citation edges may be redacted. When the originals survive, compare
		// the whole immutable submission before it can be reviewed or restored.
		submission := protocol.LearningSubmitRequest{KnowledgeProposal: actual.KnowledgeProposal, Key: r[6].(string), ExperienceID: *actual.ExperienceID}
		body, err := protocol.CanonicalLearningJSON(submission)
		if err != nil {
			return nil, err
		}
		hash, err := writeFingerprint(body)
		if err != nil || r[7] != hash {
			return nil, protocol.NewError("REVIEW_REQUIRED", "The stored procedure must match its original submission.")
		}
	}
	if head, ok := r[5].(string); ok {
		if err := s.readCandidateReviews(actual, head, allReviews); err != nil {
			return nil, err
		}
	}
	return actual, nil
}

func (s *Store) proposalEvidenceIDs(scope, id, kind string) ([]string, bool, error) {
	sources, err := s.query(`MATCH (p:Memory {scope:$scope,id:$id})-[edge:Evidence {scope:$scope,kind:$kind}]->(e:Memory {scope:$scope})
RETURN DISTINCT e.id ORDER BY e.id LIMIT 101;`, map[string]any{"scope": scope, "id": id, "kind": kind})
	if err != nil {
		return nil, false, err
	}
	const maxProposalSources = 100
	n := min(len(sources), maxProposalSources)
	ids := make([]string, n)
	for i, source := range sources[:n] {
		ids[i] = source[0].(string)
	}
	return ids, len(sources) > n, nil
}

// A history metadata group is required only for the matching memory type or status.
func readHistoryFields(group any, fields ...*string) bool {
	values, ok := group.([]any)
	if !ok || len(values) != len(fields) {
		return false
	}
	for i, field := range fields {
		value, ok := values[i].(string)
		if !ok {
			return false
		}
		*field = value
	}
	return true
}

func (s *Store) visibleEdges(r protocol.HistoryRequest, activeOnly bool) ([]protocol.RelatedMemory, error) {
	params := scopeParameters(r.Scope, r.IncludeGlobal)
	params["id"] = r.ID
	filter := ""
	end := ""
	if activeOnly {
		filter = " AND seed.status='active' AND neighbor.status='active'"
	} else {
		params["after"] = r.After
		filter = " AND edge.id > $after"
		end = " ORDER BY edge.id LIMIT " + strconv.Itoa(r.Limit+1)
	}
	edges := make([]protocol.RelatedMemory, 0)
	excerpt := "''"
	if !activeOnly {
		excerpt = "left(neighbor.text, 100)"
	}
	join, attributes := edgeAttributeProjection(r.IncludeGlobal)
	for _, walk := range []struct{ pattern, direction string }{{"-[edge:Evidence]->", "forward"}, {"<-[edge:Evidence]-", "reverse"}} {
		rows, err := s.query("MATCH (seed:Memory {id:$id})"+walk.pattern+`(neighbor:Memory)
WHERE (seed.scope=$scope OR seed.scope=$extraScope) AND (edge.scope=$scope OR edge.scope=$extraScope)
  AND (neighbor.scope=$scope OR neighbor.scope=$extraScope)`+filter+join+`
RETURN neighbor.id, neighbor.scope, neighbor.memory_type, neighbor.status, neighbor.source,
       edge.id, edge.scope, edge.kind, edge.source, `+attributes+`, coalesce(edge.created_at, ''), `+excerpt+end, params)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			var field [9]string
			for i := range field {
				value, ok := row[i].(string)
				if !ok {
					return nil, errors.New("invalid related memory or relationship")
				}
				field[i] = value
			}
			weight, okWeight := row[9].(float64)
			confidence, okConfidence := nullableNumber[float64](row[10])
			activations, okActivations := nullableNumber[int64](row[11])
			lastAt, okLastAt := row[12].(string)
			createdAt, okCreatedAt := row[13].(string)
			if !okWeight || !okConfidence || !okActivations || !okLastAt || !okCreatedAt {
				return nil, errors.New("invalid relationship attributes")
			}
			excerpt, _ := row[14].(string)
			from, to := r.ID, field[0]
			if walk.direction == "reverse" {
				// The forward row already represents this self-link.
				if from == to {
					continue
				}
				from, to = to, from
			}
			edges = append(edges, protocol.RelatedMemory{
				Excerpt: excerpt, ID: field[0], Scope: field[1], Type: field[2], Status: field[3], Source: field[4],
				Path: protocol.Path{
					RelationshipID: field[5], Scope: field[6], Kind: field[7], Source: field[8],
					FromID: from, ToID: to, Direction: walk.direction, Weight: weight, Confidence: confidence,
					ActivationCount: activations, LastActivatedAt: lastAt, CreatedAt: createdAt,
				},
			})
		}
	}
	return edges, nil
}

func nullableNumber[T float64 | int64](value any) (*T, bool) {
	if value == nil {
		return nil, true
	}
	number, ok := value.(T)
	return &number, ok
}

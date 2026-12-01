package store

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

type revisionClaims struct {
	id       string
	positive map[string]bool
	all      []string
}

type conflictPair struct {
	protocol.AdviceConflict
	outcome, winner       any
	left, right           string
	leftScope, rightScope string
	exact                 bool
}

type conflictPurpose uint8

const (
	forTaskAdvice conflictPurpose = iota
	forRevisionChange
)

func (s *Store) reviewConflicts(rev protocol.KnowledgeRevision, request protocol.TaskAdviceRequest, limit int, purpose conflictPurpose) ([]protocol.AdviceConflict, bool, error) {
	claims, incomplete, err := s.revisionClaimIDs(rev)
	if err != nil || incomplete {
		return nil, incomplete, err
	}
	// Both sources share one inspection budget, including reviews that clear
	// this candidate. One extra row detects a truncated group.
	budget := min(max(limit, 0), 256)
	pairs, err := s.legacyConflictPairs(request, rev.Scope, claims.all, budget+1)
	if err != nil {
		return nil, false, err
	}
	if len(pairs) <= budget {
		exact, err := s.exactConflictPairs(request, claims.id, budget-len(pairs)+1)
		if err != nil {
			return nil, false, err
		}
		pairs = append(pairs, exact...)
	}
	exhausted := len(pairs) > budget
	counts := make(map[string]int, len(pairs))
	partialReviews := map[string]bool{}
	if exhausted {
		partialReviews[pairs[budget].ReviewID] = true
	}
	for _, pair := range pairs {
		counts[pair.ReviewID]++
		if pair.exact {
			supporting := protocol.KnowledgeBase{KnowledgeID: pair.SupportingID, ExpectedRevision: pair.SupportingRevision}
			contrary := protocol.KnowledgeBase{KnowledgeID: pair.ContraryID, ExpectedRevision: pair.ContraryRevision}
			if supporting.Validate() != nil || contrary.Validate() != nil || supporting.KnowledgeID == contrary.KnowledgeID {
				partialReviews[pair.ReviewID] = true
				incomplete = true
			}
		}
	}
	var conflicts []protocol.AdviceConflict
	for _, pair := range pairs[:min(len(pairs), budget)] {
		// Never render only the valid half of a truncated or damaged review.
		if partialReviews[pair.ReviewID] {
			continue
		}
		if counts[pair.ReviewID] == 1 {
			resolved, err := s.resolvesConflict(pair, rev, claims, request.Context, purpose)
			if err != nil {
				return nil, false, err
			}
			if resolved {
				continue
			}
		}
		conflicts = append(conflicts, pair.AdviceConflict)
	}
	slices.SortStableFunc(conflicts, func(a, b protocol.AdviceConflict) int { return strings.Compare(a.ReviewID, b.ReviewID) })
	return conflicts, exhausted || incomplete, nil
}

// Legacy reconciliations name Memory claims. Reach them through the proposal
// and its original observations independently of the candidate's rank.
func (s *Store) revisionClaimIDs(rev protocol.KnowledgeRevision) (revisionClaims, bool, error) {
	params := map[string]any{"scope": rev.Scope, "family": rev.KnowledgeID, "ordinal": rev.Revision}
	rows, err := s.query(`MATCH (v:LearningRevision {scope:$scope,knowledge_id:$family,revision:$ordinal})
OPTIONAL MATCH (approval:LearningReview {scope:$scope,decision:'accept'}) WHERE approval.id=v.id
RETURN v.id,approval.proposal_id,v.required_contrary;`, params)
	if err != nil {
		return revisionClaims{}, false, err
	}
	if len(rows) != 1 {
		// A damaged import can alias two physical rows to one ordinal. A
		// single claim cannot be selected or explained from that identity.
		return revisionClaims{}, true, nil
	}
	revisionID, ok := rows[0][0].(string)
	if !ok {
		return revisionClaims{}, false, errors.New("invalid advice revision identity")
	}
	positive := map[string]bool{rev.KnowledgeID: true, revisionID: true}
	all := map[string]bool{}
	sources, err := s.query(`MATCH (v:LearningRevision {id:$revision,scope:$scope})-[s:LearningSupport {scope:$scope}]->(m:Memory {scope:$scope,status:'active'})
RETURN DISTINCT m.id ORDER BY m.id LIMIT 101;`, map[string]any{"scope": rev.Scope, "revision": revisionID})
	if err != nil {
		return revisionClaims{}, false, err
	}
	// Each evidence group in an admitted proposal contains at most 100 IDs.
	// A larger graph cannot be expanded safely from a partial group.
	if len(sources) > 100 {
		return revisionClaims{}, true, nil
	}
	for _, source := range sources {
		positive[source[0].(string)] = true
	}
	if proposal, ok := rows[0][1].(string); ok && rev.Scope != "global" {
		positive[proposal] = true
	}
	if rev.Scope != "global" {
		// The revision retains its own contrary observations after erasing its
		// draft. Historical incomplete imports may still have proposal links.
		query := `MATCH (v:LearningRevision {id:$id,scope:$scope})-[:LearningCounterevidence {scope:$scope}]->(m:Memory {scope:$scope,status:'active'}) `
		id := revisionID
		if proposal, ok := rows[0][1].(string); ok && rows[0][2] == nil {
			query = `MATCH (p:Memory {id:$id,scope:$scope})-[:Evidence {scope:$scope,kind:'contrary_evidence'}]->(m:Memory {scope:$scope,status:'active'}) `
			id = proposal
		}
		contrary, err := s.query(query+"RETURN DISTINCT m.id ORDER BY m.id LIMIT 101;", map[string]any{"scope": rev.Scope, "id": id})
		if err != nil || len(contrary) > 100 {
			return revisionClaims{}, len(contrary) > 100, err
		}
		for _, source := range contrary {
			all[source[0].(string)] = true
		}
	}
	maps.Copy(all, positive)

	return revisionClaims{id: revisionID, positive: positive, all: slices.Sorted(maps.Keys(all))}, false, nil
}

func (s *Store) legacyConflictPairs(request protocol.TaskAdviceRequest, claimScope string, ids []string, maxRows int) ([]conflictPair, error) {
	args := scopeParameters(request.Scope, request.IncludeGlobal)
	args["claimScope"] = claimScope
	args["claims"], args["n"] = ids, int64(maxRows)
	rows, err := s.query(`UNWIND CAST($claims AS STRING[]) AS claimID
MATCH (claim:Memory {id:claimID,scope:$claimScope,status:'active'})<-[link:Evidence {scope:$scope}]-(r:Memory {scope:$scope,status:'active',memory_type:'reconciliation'})
WHERE link.kind IN ['supporting_claim','contrary_claim']
MATCH (r)-[:Evidence {scope:$scope,kind:'supporting_claim'}]->(a:Memory {status:'active'}),
      (r)-[:Evidence {scope:$scope,kind:'contrary_claim'}]->(b:Memory {status:'active'})
WHERE a.scope IN [$scope,$extraScope] AND b.scope IN [$scope,$extraScope]
RETURN DISTINCT r.id,r.review_outcome,r.review_superseding_side,a.id,b.id ORDER BY r.id,a.id,b.id LIMIT $n;`, args)
	if err != nil {
		return nil, err
	}
	pairs := make([]conflictPair, 0, len(rows))
	for _, row := range rows {
		pairs = append(pairs, conflictPair{
			AdviceConflict: protocol.AdviceConflict{ReviewID: row[0].(string), SupportingID: row[3].(string), ContraryID: row[4].(string)},
			outcome:        row[1], winner: row[2], left: row[3].(string), right: row[4].(string),
		})
	}

	return pairs, nil
}

func (s *Store) exactConflictPairs(request protocol.TaskAdviceRequest, revisionID string, maxRows int) ([]conflictPair, error) {
	args := scopeParameters(request.Scope, request.IncludeGlobal)
	args["seed"], args["n"] = revisionID, int64(maxRows)
	exact, err := s.query(`MATCH (seed:LearningRevision {id:$seed})<-[claim:LearningClaim {scope:$scope}]-(r:Memory {scope:$scope,memory_type:'reconciliation',status:'active'})
WHERE claim.side IN ['supporting','contrary']
MATCH (r)-[:LearningClaim {scope:$scope,side:'supporting'}]->(a:LearningRevision),
(r)-[:LearningClaim {scope:$scope,side:'contrary'}]->(b:LearningRevision)
WHERE a.scope IN [$scope,$extraScope] AND b.scope IN [$scope,$extraScope]
RETURN DISTINCT r.id,r.review_outcome,r.review_superseding_side,a.id,b.id,a.knowledge_id,b.knowledge_id,a.revision,b.revision,a.scope,b.scope
ORDER BY r.id,a.id,b.id LIMIT $n;`, args)
	if err != nil {
		return nil, err
	}
	pairs := make([]conflictPair, 0, len(exact))
	for _, row := range exact {
		pair := conflictPair{outcome: row[1], winner: row[2], exact: true,
			left: row[3].(string), right: row[4].(string), leftScope: row[9].(string), rightScope: row[10].(string)}
		pair.ReviewID = row[0].(string)
		pair.SupportingID, _ = row[5].(string)
		pair.ContraryID, _ = row[6].(string)
		pair.SupportingRevision, _ = row[7].(int64)
		pair.ContraryRevision, _ = row[8].(int64)
		pairs = append(pairs, pair)
	}
	return pairs, nil
}

func (s *Store) resolvesConflict(p conflictPair, revision protocol.KnowledgeRevision, claims revisionClaims, context protocol.TaskContext, purpose conflictPurpose) (bool, error) {
	if p.outcome == "supersedes" {
		left, right := claims.positive[p.left], claims.positive[p.right]
		if p.exact {
			left, right = p.left == claims.id, p.right == claims.id
		}
		switch p.winner {
		case "supporting":
			return left && !right, nil
		case "contrary":
			return right && !left, nil
		}
	}
	if p.outcome != "different_contexts" || !p.exact {
		return false, nil
	}
	if purpose == forTaskAdvice {
		selected, err := protocol.EvaluateConditions(revision.AppliesWhen, revision.ExcludedWhen, context)
		if err != nil || selected.State != protocol.ConditionMatch {
			return false, nil
		}
	}
	peer, scope := p.right, p.rightScope
	if p.right == claims.id {
		peer, scope = p.left, p.leftScope
	}
	// Evaluate the exact opposite revision even when it was outside retrieval.
	// Its reviewed historical conditions can explain a split without moving
	// this reconciliation onto a later ordinal of the same family.
	rows, err := s.query(`MATCH (v:LearningRevision {id:$id,scope:$scope})
`+publicApprovalMatch+`RETURN v.knowledge_id,v.revision,v.payload,v.required_support,v.lifecycle,coalesce(v.is_procedure,false)`+publicApprovalColumns+";", map[string]any{"id": peer, "scope": scope})
	if err != nil || len(rows) != 1 {
		return false, err
	}
	row := rows[0]
	if row[4] != "qualified" && row[4] != "superseded" {
		return false, nil
	}
	family, _ := row[0].(string)
	ordinal, _ := row[1].(int64)
	k, err := s.adviceKnowledge(adviceCandidate{id: peer, family: family, ordinal: ordinal, scope: scope, payload: row[2], required: row[3], isProcedure: row[5] == true, publicApproval: approvalColumns(row[6:])})
	if err != nil || k.Review == nil || k.SupportStatus != "current" {
		return false, err
	}
	// Revising a claim is not a task seeking a recommendation. The reviewed
	// pair remains visible for the next decision about either exact revision.
	if purpose == forRevisionChange {
		return true, nil
	}
	other, err := protocol.EvaluateConditions(k.Revision.AppliesWhen, k.Revision.ExcludedWhen, context)
	return err == nil && other.State == protocol.ConditionMismatch, nil
}

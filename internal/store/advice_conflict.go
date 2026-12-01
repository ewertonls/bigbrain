package store

import (
	"errors"
	"maps"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Reconciliations name Memory claims. An accepted local revision can be
// reached through its proposal, its required sources, or the contrary
// observations recorded with the proposal. These identities are independent
// of the ranked page that led to this revision.
func (s *Store) adviceConflicts(rev protocol.KnowledgeRevision, _ protocol.TaskContext, includeGlobal bool, limit int) ([]protocol.AdviceConflict, bool, error) {
	params := map[string]any{"scope": rev.Scope, "family": rev.KnowledgeID, "ordinal": rev.Revision}
	rows, err := s.query(`MATCH (v:LearningRevision {scope:$scope,knowledge_id:$family,revision:$ordinal})
OPTIONAL MATCH (approval:LearningReview {scope:$scope,decision:'accept'}) WHERE approval.id=v.id
RETURN v.id,approval.proposal_id;`, params)
	if err != nil {
		return nil, false, err
	}
	if len(rows) != 1 {
		return nil, false, missingBundleBase()
	}
	revisionID, ok := rows[0][0].(string)
	if !ok {
		return nil, false, errors.New("invalid advice revision identity")
	}
	positive := map[string]bool{rev.KnowledgeID: true, revisionID: true}
	all := map[string]bool{}
	sources, err := s.query(`MATCH (v:LearningRevision {id:$revision,scope:$scope})-[s:LearningSupport {scope:$scope}]->(m:Memory {scope:$scope,status:'active'})
RETURN DISTINCT m.id ORDER BY m.id LIMIT 101;`, map[string]any{"scope": rev.Scope, "revision": revisionID})
	if err != nil {
		return nil, false, err
	}
	// Each evidence group in an admitted proposal contains at most 100 IDs.
	// A larger graph cannot be expanded safely from a partial group.
	if len(sources) > 100 {
		return nil, true, nil
	}
	for _, source := range sources {
		positive[source[0].(string)] = true
	}
	if proposal, ok := rows[0][1].(string); ok && rev.Scope != "global" {
		positive[proposal] = true
		contrary, err := s.query(`MATCH (p:Memory {id:$proposal,scope:$scope})-[:Evidence {scope:$scope,kind:'contrary_evidence'}]->(m:Memory {scope:$scope,status:'active'})
RETURN DISTINCT m.id ORDER BY m.id LIMIT 101;`, map[string]any{"scope": rev.Scope, "proposal": proposal})
		if err != nil || len(contrary) > 100 {
			return nil, len(contrary) > 100, err
		}
		for _, source := range contrary {
			all[source[0].(string)] = true
		}
	}
	maps.Copy(all, positive)

	// Probe both visible sides of a live review, even when the other family
	// was not selected by retrieval. An inaccessible side consumes no budget.
	budget := min(max(limit, 0), 256)
	args := scopeParameters(rev.Scope, includeGlobal)
	args["claims"], args["n"] = slices.Sorted(maps.Keys(all)), int64(budget+1)
	rows, err = s.query(`UNWIND CAST($claims AS STRING[]) AS claimID
MATCH (claim:Memory {id:claimID,scope:$scope,status:'active'})<-[link:Evidence {scope:$scope}]-(r:Memory {scope:$scope,status:'active',memory_type:'reconciliation'})
WHERE link.kind IN ['supporting_claim','contrary_claim']
MATCH (r)-[:Evidence {scope:$scope,kind:'supporting_claim'}]->(a:Memory {status:'active'}),
      (r)-[:Evidence {scope:$scope,kind:'contrary_claim'}]->(b:Memory {status:'active'})
WHERE a.scope IN [$scope,$extraScope] AND b.scope IN [$scope,$extraScope] AND (a.id=claim.id OR b.id=claim.id)
RETURN DISTINCT r.id,r.review_outcome,r.review_superseding_side,a.id,b.id ORDER BY r.id,a.id,b.id LIMIT $n;`, args)
	if err != nil {
		return nil, false, err
	}
	exhausted := len(rows) > budget
	var conflicts []protocol.AdviceConflict
	// A partial multi-claim review cannot be presented as a complete pair.
	var cutReview any
	if exhausted && budget > 0 && rows[budget-1][0] == rows[budget][0] {
		cutReview = rows[budget][0]
	}
	for i, row := range rows[:min(len(rows), budget)] {
		id, ok := row[0].(string)
		if !ok {
			return nil, false, errors.New("invalid advice reconciliation identity")
		}
		// Additional endpoint pairs and untyped context splits are ambiguous.
		if id == cutReview {
			continue
		}
		multiple := i > 0 && rows[i-1][0] == id || i+1 < len(rows) && rows[i+1][0] == id
		unresolved := multiple || row[1] != "supersedes"
		if !unresolved {
			switch row[2] {
			case "supporting":
				unresolved = positive[row[4].(string)]
			case "contrary":
				unresolved = positive[row[3].(string)]
			default:
				unresolved = true
			}
		}
		if unresolved {
			conflicts = append(conflicts, protocol.AdviceConflict{ReviewID: id, SupportingID: row[3].(string), ContraryID: row[4].(string)})
		}
	}
	return conflicts, exhausted, nil
}

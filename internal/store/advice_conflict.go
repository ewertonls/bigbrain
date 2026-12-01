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
func (s *Store) adviceConflicts(rev protocol.KnowledgeRevision, _ protocol.TaskContext, includeGlobal bool, limit int) ([]string, bool, error) {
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
	conflicts := map[string]bool{}
	lastID := ""
	for _, row := range rows[:min(len(rows), budget)] {
		id, ok := row[0].(string)
		if !ok {
			return nil, false, errors.New("invalid advice reconciliation identity")
		}
		// Additional endpoint pairs in a malformed review are ambiguous.
		if id == lastID || row[1] != "supersedes" {
			// Existing different_contexts prose has no checkable disjoint
			// predicates. Treat it as unresolved in this selector.
			conflicts[id] = true
		} else {
			switch row[2] {
			case "supporting":
				if positive[row[4].(string)] {
					conflicts[id] = true
				}
			case "contrary":
				if positive[row[3].(string)] {
					conflicts[id] = true
				}
			default:
				conflicts[id] = true
			}
		}
		lastID = id
	}
	return slices.Sorted(maps.Keys(conflicts)), exhausted, nil
}

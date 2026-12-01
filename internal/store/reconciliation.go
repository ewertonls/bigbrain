package store

import (
	"crypto/rand"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) Reconcile(r protocol.ReconcileRequest) (protocol.WriteResult, error) {
	if err := r.Validate(); err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("reconcile", r.Scope, r.Key, "", r, func(id string) error {
		params := map[string]any{
			"scope": r.Scope, "includeGlobal": r.IncludeGlobal, "supporting": r.SupportingID, "contrary": r.ContraryID,
			"id": id, "text": r.Text, "source": r.Source, "at": time.Now().UTC().Format(time.RFC3339Nano),
			"outcome": r.Outcome, "supersedingSide": r.SupersedingSide, "appliesWhen": r.AppliesWhen,
			"rationale": r.Rationale, "author": r.Author, "supportingLink": rand.Text(), "contraryLink": rand.Text(),
		}
		rows, err := s.query(`
MATCH (a:Memory {id:$supporting, status:'active'}), (b:Memory {id:$contrary, status:'active'})
WHERE (a.scope=$scope OR ($includeGlobal AND a.scope='global'))
  AND (b.scope=$scope OR ($includeGlobal AND b.scope='global'))
CREATE (review:Memory {id:$id, scope:$scope, text:$text, source:$source, recorded_at:$at,
  memory_type:'reconciliation', status:'active', review_outcome:$outcome, review_superseding_side:$supersedingSide,
  review_applies_when:$appliesWhen, review_rationale:$rationale, review_author:$author})
CREATE (review)-[:Evidence {id:$supportingLink, scope:$scope, kind:'supporting_claim',
  weight:1.0, source:$source, created_at:$at, activation_count:0}]->(a)
CREATE (review)-[:Evidence {id:$contraryLink, scope:$scope, kind:'contrary_claim',
  weight:1.0, source:$source, created_at:$at, activation_count:0}]->(b)
RETURN review.id;`, params)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return protocol.NewError("NOT_FOUND", "One or both claims are unavailable in the selected scope.")
		}
		return nil
	})
}

// A project owns the review. Its two claims name immutable revision rows,
// including public rows only when the caller explicitly includes that scope.
func (s *Store) ReconcileKnowledge(request protocol.KnowledgeReconcileRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("knowledge-reconcile-v1", r.Scope, r.Key, "", body, func(id string) error {
		args := scopeParameters(r.Scope, r.IncludeGlobal)
		args["a"], args["b"] = r.Supporting.KnowledgeID, r.Contrary.KnowledgeID
		heads, err := s.query(`MATCH (a:LearningHead {knowledge_id:$a}),(b:LearningHead {knowledge_id:$b})
WHERE a.scope IN [$scope,$extraScope] AND b.scope IN [$scope,$extraScope]
RETURN a.scope,a.revision,b.scope,b.revision;`, args)
		if err != nil {
			return err
		}
		if len(heads) != 1 {
			return missingBundleBase()
		}
		head := heads[0]
		if head[1] != r.Supporting.Revision || head[3] != r.Contrary.Revision {
			return protocol.NewError("STALE_REVISION", "Inspect the current revision of each claim before reconciling them.")
		}
		ids := make([]string, 0, 2)
		for i, claim := range []protocol.ReconciliationRevision{r.Supporting, r.Contrary} {
			base := protocol.KnowledgeBase{KnowledgeID: claim.KnowledgeID, ExpectedRevision: claim.Revision}
			v, err := s.reviewedRevisionForChange(head[2*i].(string), base, "qualified")
			if err != nil {
				return err
			}
			if v.supportStatus != "current" {
				return protocol.NewError("REVIEW_REQUIRED", "Both claims need current reviewed support.")
			}
			ids = append(ids, v.id)
		}
		rows, err := s.query(`MATCH (a:LearningRevision {id:$supporting}),(b:LearningRevision {id:$contrary})
CREATE (m:Memory {id:$id,scope:$scope,memory_type:'reconciliation',status:'active',
text:$text,source:$source,recorded_at:$at,review_outcome:$outcome,review_superseding_side:$winner,
review_applies_when:'',review_author:$author,review_rationale:$rationale}),
(m)-[:LearningClaim {scope:$scope,side:'supporting'}]->(a),
(m)-[:LearningClaim {scope:$scope,side:'contrary'}]->(b)
RETURN m.id;`, map[string]any{"id": id, "scope": r.Scope, "supporting": ids[0], "contrary": ids[1],
			"text": r.Text, "source": r.Source, "at": time.Now().UTC().Format(time.RFC3339Nano),
			"outcome": r.Outcome, "winner": r.SupersedingSide, "author": r.Author, "rationale": r.Rationale})
		if err == nil && (len(rows) != 1 || rows[0][0] != id) {
			return missingBundleBase()
		}
		return err
	})
}

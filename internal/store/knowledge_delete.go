package store

import (
	"log"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Delete the owned family, including its searchable text and approval records.
// Application events retain the exact family ID and ordinal they acted upon.
func (s *Store) DeleteKnowledge(r protocol.MemoryWriteRequest) (protocol.WriteResult, error) {
	if err := r.Validate(); err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	result, err := s.write("knowledge-delete-v1", r.Scope, r.Key, r.ID, body, func(id string) error {
		params := map[string]any{"id": id, "scope": r.Scope}
		head := "MATCH (h:LearningHead {scope:$scope,knowledge_id:$id}) "
		rows, err := s.query(head+"RETURN h.revision;", params)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return missingBundleBase()
		}
		if err := s.noticeKnowledgeDeletion(r.Scope, id); err != nil {
			return err
		}
		revisions := "MATCH (v:LearningRevision {scope:$scope,knowledge_id:$id}) "
		// Public revisions can have a creation receipt in their origin project.
		// The owned revision identifies the receipt, whose own scope binds its hash.
		for {
			rows, err := s.query(`MATCH (r:Receipt) WHERE
(r.operation IN ['knowledge-qualify-v1','knowledge-revise-v1','knowledge-publish-v1'] AND EXISTS {
 MATCH (v:LearningRevision {scope:$scope,knowledge_id:$id}) WHERE v.id=r.result_id })
OR ($scope='global' AND r.operation IN ['knowledge-publish-v1','procedure-publish-v1'] AND r.result_id=$id)
RETURN r.key,r.operation,r.scope,r.fingerprint LIMIT 1024;`, params)
			if err != nil {
				return err
			}
			if err := s.tombstoneReceipts(rows); err != nil {
				return err
			}
			if len(rows) < 1024 {
				break
			}
		}
		if r.Scope == "global" {
			if _, err := s.query("MATCH (a:LearningPublicApproval {id:$id}) DELETE a;", params); err != nil {
				return err
			}
		}
		for _, stmt := range []string{
			revisions + "MATCH (p:Memory {scope:$scope}) WHERE p.candidate_review_id=v.id SET p.candidate_review_id=NULL;",
			revisions + "MATCH (r:LearningReview {scope:$scope}) WHERE r.id=v.id DELETE r;",
			revisions + "DETACH DELETE v;",
			head + "DELETE h;",
		} {
			if _, err := s.query(stmt, params); err != nil {
				return err
			}
		}
		return nil
	})
	// Replay can finish cleanup after a crash or an unavailable cache.
	if err == nil {
		if cleanupErr := s.removeKnowledgeVector(r.Scope, r.ID); cleanupErr != nil {
			log.Printf("Cannot remove cached knowledge embedding for %s: %v", r.Scope, cleanupErr)
		}
	}
	return result, err
}

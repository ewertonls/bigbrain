package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) Invalidate(r protocol.InvalidateRequest) (protocol.WriteResult, error) {
	if err := r.Validate(); err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("invalidate", r.Scope, r.Key, r.ID, r, func(id string) error {
		if err := s.invalidateMemory(r); err != nil {
			return err
		}
		return s.noticeMemoryChange(r.Scope, id)
	})
}

func (s *Store) invalidateMemory(r protocol.InvalidateRequest) error {
	status, err := s.ownedStatus(r.Scope, r.ID)
	if err != nil {
		return err
	}
	if status == "invalidated" {
		return protocol.NewError("ALREADY_INVALIDATED", "The memory already has a recorded invalidation.")
	}
	_, err = s.query(`MATCH (m:Memory {id:$id, scope:$scope})
SET m.status='invalidated', m.invalid_reason=$reason, m.invalid_source=$source, m.invalid_at=$at;`,
		map[string]any{"id": r.ID, "scope": r.Scope, "reason": r.Reason, "source": r.Source, "at": time.Now().UTC().Format(time.RFC3339Nano)})
	return err
}

func (s *Store) ownedStatus(scope, id string) (string, error) {
	rows, err := s.query("MATCH (m:Memory {id:$id, scope:$scope}) RETURN m.status;", map[string]any{"id": id, "scope": scope})
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", protocol.NewError("NOT_FOUND", "Memory not found in the selected scope.")
	}
	status, ok := rows[0][0].(string)
	if !ok {
		return "", errors.New("invalid memory status")
	}
	return status, nil
}

// Foundation receipts contain a hash of the canonical request. Bind the
// operation and scope to that hash before discarding their stored values.
func removedFingerprint(operation, scope, payloadHash string) string {
	sum := sha256.Sum256([]byte(operation + "\x00" + scope + "\x00" + payloadHash))
	return hex.EncodeToString(sum[:])
}

const incidentEdges = "MATCH (:Memory {id:$id})-[e:Evidence]-(:Memory) "
const incidentEvents = incidentEdges + "MATCH (f:FeedbackEvent) WHERE f.relationship_id=e.id "

func (s *Store) tombstoneCreationReceipts(id string) error {
	rows, err := s.query(`
MATCH (r:Receipt) WHERE r.operation IN ['record', 'consolidate', 'publish', 'reconcile', 'evidence-record-v1', 'experience-start-v1','learning-submit-v1','procedure-submit-v1','knowledge-reconcile-v1'] AND r.result_id=$id
RETURN r.key, r.operation, r.scope, r.fingerprint
UNION
`+incidentEdges+`MATCH (r:Receipt) WHERE r.operation='link' AND r.result_id=e.id
RETURN r.key, r.operation, r.scope, r.fingerprint
UNION
`+incidentEvents+`MATCH (r:Receipt) WHERE r.operation IN ['feedback', 'forget', 'review-weight'] AND r.result_id=f.id
RETURN r.key, r.operation, r.scope, r.fingerprint;`, map[string]any{"id": id})
	if err != nil {
		return err
	}
	return s.tombstoneReceipts(rows)
}

func (s *Store) tombstoneReceipts(rows [][]any) error {
	// The binding materializes the entire list in native memory on each call.
	for batch := range slices.Chunk(rows, 1024) {
		tombstones := make([][]string, 0, len(batch))
		for _, row := range batch {
			key, okKey := row[0].(string)
			op, okOp := row[1].(string)
			scope, okScope := row[2].(string)
			hash, okHash := row[3].(string)
			if !okKey || !okOp || !okScope || !okHash {
				return errors.New("invalid creation receipt")
			}
			tombstones = append(tombstones, []string{key, removedFingerprint(op, scope, hash)})
		}
		_, err := s.query(`UNWIND CAST($tombstones AS STRING[][]) AS entry
MATCH (r:Receipt {key:entry[1]})
SET r.operation=NULL, r.scope=NULL, r.result_id=NULL, r.fingerprint=entry[2], r.deleted=true;`, map[string]any{"tombstones": tombstones})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Delete(r protocol.MemoryWriteRequest) (protocol.WriteResult, error) {
	if err := r.Validate(); err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("delete", r.Scope, r.Key, r.ID, r, func(id string) error {
		// Record private review work before removing its only derivation.
		if r.Scope == "global" {
			if err := s.clearPublicationNotice(id, "lesson"); err != nil {
				return err
			}
		} else if err := s.noticeMemoryChange(r.Scope, id); err != nil {
			return err
		}
		if err := s.deleteMemory(r.Scope, id); err != nil {
			return err
		}
		// Accepted decisions identify independently retained revisions. Erase
		// their link to the proposal, and tombstone all other decisions with it.
		if err := s.deleteCandidateReviews(r.Scope, id); err != nil {
			return err
		}
		params := map[string]any{"id": id, "scope": r.Scope}
		rows, err := s.query("MATCH (e:LearningExperience {id:$id,scope:$scope}) RETURN e.id;", params)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			if err := s.deleteEpisode(params); err != nil {
				return err
			}
		}
		for _, field := range []struct{ table, column string }{
			{"LearningExperience", "evidence_ids"}, {"LearningAttempt", "evidence_ids"},
			{"LearningOutcome", "verification_evidence_ids"}, {"LearningOutcome", "utility_evidence_ids"},
		} {
			property := "n." + field.column
			_, err := s.query("MATCH (n:"+field.table+" {scope:$scope}) WHERE $id IN "+property+
				" UNWIND "+property+" AS ref WITH n, collect(CAST(CASE WHEN ref=$id THEN NULL ELSE ref END AS STRING)) AS kept"+
				" SET "+property+" = coalesce(list_sort(CAST(kept AS STRING[])), CAST([] AS STRING[]));", params)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// Called in the same write transaction as the anchor deletion. Tombstone
// children before removing attempts, which identify their outcome ownership.
func (s *Store) deleteEpisode(params map[string]any) error {
	if _, err := s.query(episodeOutcomes+` WITH o
MATCH (v:LearningRevision {scope:$scope})-[:LearningAssessmentSupport {scope:$scope}]->(o) `+staleRevision, params); err != nil {
		return err
	}
	// A later observation may cite the owning attempt as its evidence group.
	// The observation and its write receipt survive erasure of that attempt.
	if _, err := s.query(episodeAttempts+`MATCH (m:Memory {scope:$scope}) WHERE m.evidence_group_id=a.id SET m.evidence_group_id=NULL;`, params); err != nil {
		return err
	}
	for _, child := range []struct{ match, variable, operation string }{
		{episodeOutcomes, "o", "outcome-assess-v1"}, {episodeApplicationEvents, "ev", "application-record-v1"}, {episodeAttempts, "a", "attempt-record-v1"},
	} {
		query := child.match + " WITH " + child.variable +
			" MATCH (r:Receipt {scope:$scope,operation:'" + child.operation + "'}) WHERE r.result_id=" + child.variable + ".id" +
			" RETURN r.key,r.operation,r.scope,r.fingerprint LIMIT 1024;"
		for {
			rows, err := s.query(query, params)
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
		if _, err := s.query(child.match+"DETACH DELETE "+child.variable+";", params); err != nil {
			return err
		}
	}
	if _, err := s.query(episodeApplications+"DELETE app;", params); err != nil {
		return err
	}
	_, err := s.query("MATCH (p:Memory {scope:$scope,candidate_experience_id:$id}) SET p.candidate_experience_id=NULL;", params)
	if err != nil {
		return err
	}
	_, err = s.query("MATCH (e:LearningExperience {scope:$scope,id:$id}) DELETE e;", params)
	return err
}

// Remove a Memory and its incident Foundation-era history inside the
// caller's transaction, retaining only the irreversible creation tombstones.
func (s *Store) deleteMemory(scope, id string) error {
	if _, err := s.ownedStatus(scope, id); err != nil {
		return err
	}
	// A global deletion also removes incident project-owned edges. Their
	// receipts are updated here without returning their IDs or sources.
	if err := s.tombstoneCreationReceipts(id); err != nil {
		return err
	}
	params := map[string]any{"id": id}
	for _, statement := range []string{
		incidentEvents + "WITH DISTINCT f DELETE f;",
		incidentEdges + "MATCH (a:EdgeAdjustment) WHERE a.relationship_id=e.id WITH DISTINCT a DELETE a;",
		"MATCH (f:FeedbackEvent {evidence_id:$id}) SET f.evidence_id=NULL;",
		"MATCH (m:Memory {id:$id}) DETACH DELETE m;",
	} {
		if _, err := s.query(statement, params); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) deleteCandidateReviews(scope, id string) error {
	params := map[string]any{"scope": scope, "id": id}
	for {
		rows, err := s.query(`MATCH (v:LearningReview {scope:$scope,proposal_id:$id}), (r:Receipt {scope:$scope,operation:'knowledge-qualify-v1'})
WHERE v.decision <> 'accept' AND r.result_id=v.id RETURN r.key,r.operation,r.scope,r.fingerprint LIMIT 1024;`, params)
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
	if _, err := s.query(`MATCH (v:LearningReview {scope:$scope,proposal_id:$id}) WHERE v.decision <> 'accept' DELETE v;`, params); err != nil {
		return err
	}
	_, err := s.query(`MATCH (v:LearningReview {scope:$scope,proposal_id:$id,decision:'accept'}) SET v.proposal_id=NULL,v.previous_id=NULL;`, params)
	return err
}

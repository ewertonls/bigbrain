package store

import (
	"errors"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Keep a single actionable notice per public artifact in its approving
// project. Source IDs, deleted text and the private event are not retained.
const structuredNotice = `
MATCH (pub:LearningRevision {scope:'global'})-[:LearningPublication {scope:$scope}]->(v)
WITH DISTINCT pub.knowledge_id AS publicID
MERGE (n:LearningPublicationNotice {id:$scope + '/knowledge_revision/' + publicID})
ON CREATE SET n.publication_id=publicID,n.scope=$scope,n.publication_kind='knowledge_revision';`

const staleRevision = "WITH DISTINCT v SET v.material_stale=true WITH v " + structuredNotice

const legacyNotice = `
MATCH (pub:Memory {scope:'global',memory_type:'lesson'})-[:Evidence {kind:'published_from',scope:$scope}]->(proposal)
WITH DISTINCT pub.id AS publicID
MERGE (n:LearningPublicationNotice {id:$scope + '/lesson/' + publicID})
ON CREATE SET n.publication_id=publicID,n.scope=$scope,n.publication_kind='lesson';`

func (s *Store) noticeMemoryChange(scope, id string) error {
	if scope == "global" {
		return nil
	}
	args := map[string]any{"scope": scope, "id": id}
	for _, stmt := range []string{
		"MATCH (proposal:Memory {id:$id,scope:$scope,memory_type:'lesson_proposal'}) " + legacyNotice,
		"MATCH (e:Memory {id:$id,scope:$scope})<-[:Evidence {scope:$scope,kind:'derived_from'}]-(proposal:Memory {scope:$scope,memory_type:'lesson_proposal'}) " + legacyNotice,
		"MATCH (e:Memory {id:$id,scope:$scope})<-[s:LearningSupport|LearningCounterevidence]-(v:LearningRevision {scope:$scope}) WHERE s.scope=$scope " + staleRevision,
		`MATCH (v:LearningRevision {scope:$scope})-[dep:LearningAssessmentSupport {scope:$scope}]->(o:LearningOutcome {scope:$scope})
WHERE (dep.verification_count IS NOT NULL AND $id IN o.verification_evidence_ids)
OR (dep.utility_count IS NOT NULL AND $id IN o.utility_evidence_ids) ` + staleRevision,
	} {
		if _, err := s.query(stmt, args); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) noticeKnowledgeDeletion(scope, id string) error {
	if scope == "global" {
		return s.clearPublicationNotice(id, "knowledge_revision")
	}
	_, err := s.query("MATCH (v:LearningRevision {scope:$scope,knowledge_id:$id}) "+structuredNotice, map[string]any{"id": id, "scope": scope})
	return err
}

func (s *Store) clearPublicationNotice(id, kind string) error {
	_, err := s.query("MATCH (n:LearningPublicationNotice {publication_id:$id,publication_kind:$kind}) DELETE n;", map[string]any{"id": id, "kind": kind})
	return err
}

func (s *Store) noticeAssessmentChange(scope, previous string) error {
	_, err := s.query(`MATCH (o:LearningOutcome {scope:$scope,id:$id})<-[:LearningAssessmentSupport {scope:$scope}]-(v:LearningRevision {scope:$scope}) `+staleRevision,
		map[string]any{"scope": scope, "id": previous})
	return err
}

func (s *Store) PublicationNotices(r protocol.PublicationNoticesRequest) (protocol.PublicationNoticesResult, error) {
	var result protocol.PublicationNoticesResult
	if err := r.Validate(); err != nil {
		return result, err
	}
	rows, err := s.query(`MATCH (n:LearningPublicationNotice {scope:$scope}) WHERE n.id > ($scope + '/' + $after)
RETURN n.publication_id,n.publication_kind ORDER BY n.id LIMIT $limit;`,
		map[string]any{"scope": r.Scope, "after": r.After, "limit": int64(r.Limit + 1)})
	if err != nil {
		return result, err
	}
	result.Notices = make([]protocol.PublicationNotice, 0, min(len(rows), r.Limit))
	for _, row := range rows[:min(len(rows), r.Limit)] {
		id, validID := row[0].(string)
		kind, validKind := row[1].(string)
		if !validID || !validKind || id == "" || (kind != "lesson" && kind != "knowledge_revision") {
			return result, errors.New("invalid publication review notice")
		}
		result.Notices = append(result.Notices, protocol.PublicationNotice{PublicationID: id, PublicationKind: kind})
	}
	if len(rows) > r.Limit {
		last := result.Notices[r.Limit-1]
		result.NextCursor = last.PublicationKind + "/" + last.PublicationID
	}
	return result, nil
}

func (s *Store) savePublicationNotice(scope, publicID, kind string) error {
	_, err := s.query(`MERGE (n:LearningPublicationNotice {id:$scope + '/' + $kind + '/' + $public})
ON CREATE SET n.publication_id=$public,n.scope=$scope,n.publication_kind=$kind;`,
		map[string]any{"scope": scope, "public": publicID, "kind": kind})
	return err
}

// A legacy proposal has no original source count. Its consolidate receipt
// binds the sorted citations, so even a partially erased set is detectable.
func (s *Store) checkLegacyPublications(predicate string, args map[string]any) (string, bool, error) {
	rows, err := s.query(`MATCH (pub:Memory {scope:'global',memory_type:'lesson'})-[p:Evidence {kind:'published_from'}]->(m:Memory {memory_type:'lesson_proposal'})
WHERE p.scope=m.scope AND `+predicate+`
OPTIONAL MATCH (w:Receipt {operation:'consolidate',deleted:false}) WHERE w.scope=m.scope AND w.result_id=m.id
RETURN pub.id,m.scope,m.id,m.status,m.proposal_origin,m.text,m.proposal_applies_when,m.proposal_rationale,m.proposal_producer,m.source,w.key,w.fingerprint,
EXISTS {MATCH (m)-[d:Evidence {kind:'derived_from'}]->(e:Memory {status:'invalidated'}) WHERE d.scope=m.scope AND e.scope=m.scope}
ORDER BY pub.id LIMIT 32;`, args)
	if err != nil {
		return "", false, err
	}
	for _, row := range rows {
		publicID := row[0].(string)
		scope, id := row[1].(string), row[2].(string)
		ids, more, err := s.proposalEvidenceIDs(scope, id, "derived_from")
		if err != nil {
			return "", false, err
		}
		review := row[3] != "active" || row[12] == true || more || len(ids) == 0
		if key, ok := row[10].(string); ok && !review {
			r := protocol.ConsolidateRequest{Scope: scope, Key: key, EvidenceIDs: ids}
			if row[4] == "external" {
				p := &protocol.ExternalProposal{}
				// Preserve the historical request shape exactly, including a
				// normalized external source, when rebuilding the receipt.
				p.Text, _ = row[5].(string)
				p.AppliesWhen, _ = row[6].(string)
				p.Rationale, _ = row[7].(string)
				p.Producer, _ = row[8].(string)
				p.Source, _ = row[9].(string)
				r.ExternalProposal = p
			}
			fingerprint, err := writeFingerprint(r.Canonical())
			if err != nil {
				return "", false, err
			}
			review = fingerprint != row[11]
		}
		if review {
			if err := s.savePublicationNotice(scope, publicID, "lesson"); err != nil {
				return "", false, err
			}
		}
	}

	if len(rows) < 32 {
		return "", false, nil
	}
	return rows[len(rows)-1][0].(string), true, nil
}

func (s *Store) backfillLegacyNotices() error {
	cursor := ""
	for {
		next, more, err := s.checkLegacyPublications("pub.id>$after", map[string]any{"after": cursor})
		if err != nil || !more {
			return err
		}
		cursor = next
	}
}

// An erased private origin detaches its derivation. While the public
// artifact exists, its creation receipt still identifies the approving project.
func (s *Store) backfillPublicationNotices() error {
	for _, stmt := range []string{
		`MATCH (w:Receipt {operation:'publish',deleted:false}), (p:Memory {memory_type:'lesson',scope:'global'})
WHERE w.result_id=p.id AND NOT EXISTS {
 MATCH (p)-[d:Evidence {kind:'published_from'}]->(m:Memory) WHERE d.scope=w.scope AND m.scope=w.scope
} WITH DISTINCT w.scope AS owner,p.id AS publicID
MERGE (n:LearningPublicationNotice {id:owner + '/lesson/' + publicID})
ON CREATE SET n.publication_id=publicID,n.scope=owner,n.publication_kind='lesson';`,
		`MATCH (w:Receipt {operation:'knowledge-publish-v1',deleted:false}), (p:LearningRevision {scope:'global'})
WHERE w.result_id=p.id AND NOT EXISTS {
 MATCH (p)-[d:LearningPublication]->(v:LearningRevision) WHERE d.scope=w.scope AND v.scope=w.scope
} WITH DISTINCT w.scope AS owner,p.knowledge_id AS publicID
MERGE (n:LearningPublicationNotice {id:owner + '/knowledge_revision/' + publicID})
ON CREATE SET n.publication_id=publicID,n.scope=owner,n.publication_kind='knowledge_revision';`,
	} {
		if _, err := s.query(stmt, nil); err != nil {
			return err
		}
	}
	if err := s.backfillLegacyNotices(); err != nil {
		return err
	}
	// Process pages inside the migration transaction; support checking uses
	// the same current graph and exact evidence counts as the advice reader.
	cursor := ""
	for {
		rows, err := s.query(`MATCH (pub:LearningRevision {scope:'global'})-[p:LearningPublication]->(v:LearningRevision)
WHERE p.scope=v.scope AND pub.id>$after RETURN pub.id,v.id,v.scope,v.required_support,pub.knowledge_id ORDER BY pub.id LIMIT 128;`, map[string]any{"after": cursor})
		if err != nil {
			return err
		}
		for _, row := range rows {
			publicID, revisionID, scope := row[4].(string), row[1].(string), row[2].(string)
			status, err := s.revisionSupportStatus(scope, revisionID, row[3])
			if err != nil {
				return err
			}
			if status != "current" {
				if err := s.savePublicationNotice(scope, publicID, "knowledge_revision"); err != nil {
					return err
				}
			}
			cursor = row[0].(string)
		}
		if len(rows) < 128 {
			return nil
		}
	}
}

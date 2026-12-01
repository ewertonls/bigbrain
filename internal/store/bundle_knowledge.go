package store

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// A related proposal, review or revision may carry an entire memory. Discover
// identifiers first and bound the records before returning them to the bundle.
const maxRelatedRecords = 256

type relatedMaterial struct {
	records   []json.RawMessage
	bytes     int
	truncated bool
}

func (m *relatedMaterial) add(raw json.RawMessage) bool {
	if len(m.records) == maxRelatedRecords || m.bytes+len(raw) > protocol.MaxLearningResponseBytes {
		m.truncated = true
		return false
	}
	m.records = append(m.records, raw)
	m.bytes += len(raw)
	return true
}

func (m *relatedMaterial) record(fields any) error {
	raw, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	m.add(raw)
	return nil
}

func (s *Store) relatedIDs(stmt string, params map[string]any) ([]string, bool, error) {
	rows, err := s.query(stmt+" LIMIT 257;", params)
	if err != nil {
		return nil, false, err
	}
	out := make([]string, 0, min(len(rows), maxRelatedRecords))
	for _, row := range rows[:min(len(rows), maxRelatedRecords)] {
		id, ok := row[0].(string)
		if !ok {
			return nil, false, errors.New("invalid related record ID")
		}
		out = append(out, id)
	}
	return out, len(rows) > maxRelatedRecords, nil
}

func (s *Store) relatedBundleRecords(scope string, evidenceIDs []string, base *protocol.KnowledgeBase, selection bundleSelection) ([]json.RawMessage, bool, error) {
	var material relatedMaterial
	var revisions, proposals []string
	if base != nil {
		rows, err := s.query(`MATCH (h:LearningHead {scope:$scope,knowledge_id:$family}) RETURN h.revision;`,
			map[string]any{"scope": scope, "family": base.KnowledgeID})
		if err != nil {
			return nil, false, err
		}
		if len(rows) == 0 {
			return nil, false, missingBundleBase()
		}
		if rows[0][0] != base.ExpectedRevision {
			return nil, false, protocol.NewError("STALE_REVISION", "Prepare again with the current knowledge revision.")
		}
		ordinals := []int64{base.ExpectedRevision}
		if selection.restoreRevision != nil {
			ordinals = append(ordinals, *selection.restoreRevision)
		}
		for _, ordinal := range ordinals {
			rows, err = s.query(`MATCH (v:LearningRevision {scope:$scope,knowledge_id:$family,revision:$ordinal})
RETURN v.id;`, map[string]any{"scope": scope, "family": base.KnowledgeID, "ordinal": ordinal})
			if err != nil {
				return nil, false, err
			}
			if len(rows) != 1 {
				return nil, false, missingBundleBase()
			}
			id := rows[0][0].(string)
			revisions = append(revisions, id)
			if selection.restoreRevision == nil && !selection.publication {
				continue
			}
			review, _, err := s.qualificationReview(scope, id)
			if err != nil {
				return nil, false, err
			}
			if review == nil || review.Decision != "accept" {
				return nil, false, protocol.NewError("REVIEW_REQUIRED", "The selected revision requires its recorded approval.")
			}
			if review.ProposalID != "" {
				proposals = append(proposals, review.ProposalID)
			}
			// Bind the exact approval. Restoration also identifies which of
			// the two reviewed ordinals supplies the content being restored.
			fields := map[string]any{"kind": "publication_review", "id": id, "scope": scope,
				"knowledge_id": base.KnowledgeID, "revision": ordinal, "review": review}
			if selection.restoreRevision != nil {
				fields["kind"] = "restore_review"
				fields["restore_target"] = ordinal == *selection.restoreRevision
			}
			if err := material.record(fields); err != nil {
				return nil, false, err
			}
		}
	}

	additional := map[string]bool{}
	claims := slices.Clone(evidenceIDs)
	var overflow bool
	if len(evidenceIDs) > 0 {
		foundProposals, more, err := s.relatedIDs(`MATCH (p:Memory {scope:$scope,memory_type:'lesson_proposal'})
-[edge:Evidence {scope:$scope}]->(e:Memory {scope:$scope})
WHERE p.id<>$exclude AND e.id IN CAST($ids AS STRING[]) AND (edge.kind='derived_from' OR (p.proposal_origin='structured' AND edge.kind='contrary_evidence'))
RETURN DISTINCT p.id ORDER BY p.id`, map[string]any{"scope": scope, "ids": evidenceIDs, "exclude": selection.excludeCandidate})
		if err != nil {
			return nil, false, err
		}
		overflow = more
		proposals = append(proposals, foundProposals...)
		found, more, err := s.relatedIDs(`MATCH (v:LearningRevision {scope:$scope})-[link:LearningSupport {scope:$scope}]->(m:Memory {scope:$scope}),
(h:LearningHead {scope:$scope}) WHERE m.id IN CAST($ids AS STRING[]) AND h.knowledge_id=v.knowledge_id AND h.revision=v.revision
RETURN DISTINCT v.id ORDER BY v.id`, map[string]any{"scope": scope, "ids": evidenceIDs})
		if err != nil {
			return nil, false, err
		}
		overflow = overflow || more
		revisions = append(revisions, found...)
	}
	if len(revisions) > 0 {
		endpoints, drafts, partial, err := s.bundleRevisionReconciliations(scope, revisions, &material)
		if err != nil || material.truncated {
			return material.records, true, err
		}
		revisions = append(revisions, endpoints...)
		proposals = append(proposals, drafts...)
		overflow = overflow || partial
	}
	slices.Sort(proposals)
	for _, id := range slices.Compact(proposals) {
		refs, partial, err := s.bundleProposal(scope, id, &material)
		if err != nil {
			return nil, false, err
		}
		if material.truncated {
			return material.records, true, nil
		}
		overflow = overflow || partial
		claims = append(claims, id)
		for _, ref := range refs {
			additional[ref] = true
		}
	}

	slices.Sort(revisions)
	for _, id := range slices.Compact(revisions) {
		family, refs, more, err := s.bundleRevision(scope, id, &material)
		if err != nil {
			return nil, false, err
		}
		if material.truncated {
			return material.records, true, nil
		}
		overflow = overflow || more
		claims = append(claims, id, family)
		for _, ref := range refs {
			additional[ref] = true
		}
	}
	for id := range additional {
		claims = append(claims, id)
	}
	slices.Sort(claims)
	claims = slices.Compact(claims)
	if len(claims) > 0 {
		reviews, more, err := s.relatedIDs(`MATCH (r:Memory {scope:$scope,memory_type:'reconciliation'})
-[edge:Evidence {scope:$scope}]->(m:Memory {scope:$scope}) WHERE edge.kind IN ['supporting_claim','contrary_claim']
AND m.id IN CAST($ids AS STRING[]) RETURN DISTINCT r.id ORDER BY r.id`, map[string]any{"scope": scope, "ids": claims})
		if err != nil {
			return nil, false, err
		}
		overflow = overflow || more
		for _, id := range reviews {
			refs, partial, err := s.bundleReconciliation(scope, id, &material)
			if err != nil {
				return nil, false, err
			}
			if material.truncated {
				return material.records, true, nil
			}
			overflow = overflow || partial
			for _, ref := range refs {
				additional[ref] = true
			}
		}
	}
	// Only additional original evidence goes to the evidence projector; the
	// caller already owns the episode's evidence records.
	for _, id := range evidenceIDs {
		delete(additional, id)
	}
	var ids []string
	for id := range additional {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if len(ids) > 0 {
		records, more, err := s.bundleEvidence(scope, ids)
		if err != nil {
			return nil, false, err
		}
		overflow = overflow || more
		for _, raw := range records {
			if !material.add(raw) {
				break
			}
		}
	}
	return material.records, overflow || material.truncated, nil
}

func missingBundleBase() error {
	return protocol.NewError("NOT_FOUND", "The requested knowledge revision is unavailable in this project.")
}

// Include the exact opposing revision and both sets of originals in the
// project bundle. Expand one hop from the original material only.
func (s *Store) bundleRevisionReconciliations(scope string, revisions []string, material *relatedMaterial) (endpoints, drafts []string, partial bool, err error) {
	ids, partial, err := s.relatedIDs(`UNWIND CAST($ids AS STRING[]) AS seedID
MATCH (v:LearningRevision {scope:$scope,id:seedID})<-[edge:LearningClaim {scope:$scope}]-(r:Memory {scope:$scope,memory_type:'reconciliation'})
WHERE edge.side IN ['supporting','contrary'] RETURN DISTINCT r.id ORDER BY r.id`, map[string]any{"scope": scope, "ids": revisions})
	if err != nil {
		return nil, nil, false, err
	}
	for _, id := range ids {
		// A project-owned decision is material even when one endpoint lies
		// outside the bundle. Read only the local edges and their originals.
		rows, err := s.query(`MATCH (r:Memory {scope:$scope,id:$id})-[edge:LearningClaim {scope:$scope}]->(v:LearningRevision {scope:$scope})
OPTIONAL MATCH (approval:LearningReview {scope:$scope,decision:'accept'}) WHERE approval.id=v.id
RETURN r.text,r.source,r.status,r.review_outcome,r.review_superseding_side,r.review_rationale,r.review_author,edge.side,v.id,approval.proposal_id
ORDER BY edge.side LIMIT 3;`, map[string]any{"scope": scope, "id": id})
		if err != nil {
			return nil, nil, false, err
		}
		if len(rows) < 1 || len(rows) > 2 || len(rows) == 2 && rows[0][7] == rows[1][7] {
			partial = true
			continue
		}
		r := rows[0]
		fields := map[string]any{"kind": "revision_reconciliation", "id": id, "scope": scope,
			"text": r[0], "source": r[1], "status": r[2], "outcome": r[3], "superseding_side": r[4],
			"rationale": r[5], "author": r[6], "supporting_revision_id": nil, "contrary_revision_id": nil}
		for _, row := range rows {
			side, _ := row[7].(string)
			if side != "supporting" && side != "contrary" {
				partial = true
				continue
			}
			fields[side+"_revision_id"] = row[8]
			endpoints = append(endpoints, row[8].(string))
			if draft, ok := row[9].(string); ok {
				drafts = append(drafts, draft)
			}
		}
		if err := material.record(fields); err != nil || material.truncated {
			return nil, nil, true, err
		}
	}
	return endpoints, drafts, partial, nil
}

func (s *Store) bundleProposal(scope, id string, material *relatedMaterial) ([]string, bool, error) {
	params := map[string]any{"scope": scope, "id": id}
	rows, err := s.query(`MATCH (p:Memory {scope:$scope,id:$id,memory_type:'lesson_proposal'})
RETURN p.text,p.source,p.status,p.proposal_origin,p.proposal_producer,p.proposal_applies_when,p.proposal_rationale;`, params)
	if err != nil {
		return nil, false, err
	}
	if len(rows) != 1 {
		return nil, false, errors.New("related proposal missing from snapshot")
	}
	r := rows[0]
	if r[3] == "structured" {
		candidate, err := s.candidateHistory(scope, id, false)
		if err != nil {
			return nil, false, err
		}
		refs := slices.Concat(candidate.SupportingEvidenceIDs, candidate.ContraryEvidenceIDs)
		return refs, false, material.record(candidate)
	}
	refs, partial, err := s.proposalEvidenceIDs(scope, id, "derived_from")
	if err != nil {
		return nil, false, err
	}
	return refs, partial, material.record(map[string]any{"kind": "legacy_proposal", "id": id, "scope": scope, "text": r[0], "source": r[1], "status": r[2], "origin": r[3], "producer": r[4], "applies_when": r[5], "rationale": r[6], "evidence_ids": refs})
}

func (s *Store) bundleRevision(scope, id string, material *relatedMaterial) (string, []string, bool, error) {
	params := map[string]any{"scope": scope, "id": id}
	rows, err := s.query(`MATCH (v:LearningRevision {scope:$scope,id:$id})
OPTIONAL MATCH (a:LearningReview {scope:$scope,id:$id})
RETURN v.knowledge_id,v.revision,v.lifecycle,CASE WHEN size(v.payload)<=65536 THEN v.payload ELSE NULL END,v.required_support,
coalesce(v.is_procedure,false),a.procedure_digest IS NOT NULL;`, params)
	if err != nil {
		return "", nil, false, err
	}
	if len(rows) != 1 {
		return "", nil, false, missingBundleBase()
	}
	r := rows[0]
	family, ok := r[0].(string)
	payload, valid := r[3].(string)
	required, typed := r[4].(int64)
	var shape struct {
		KnowledgeKind string          `json:"knowledge_kind"`
		Procedure     json.RawMessage `json:"procedure"`
	}
	markedProcedure := r[5] == true || r[6] == true
	if !ok || !typed || (!markedProcedure && (!valid || json.Unmarshal([]byte(payload), &shape) != nil)) {
		return "", nil, false, errors.New("invalid knowledge revision in database")
	}
	refs, more, err := s.relatedIDs(`MATCH (v:LearningRevision {scope:$scope,id:$id})-[:LearningSupport {scope:$scope}]->(e:Memory {scope:$scope})
RETURN DISTINCT e.id ORDER BY e.id`, params)
	if err != nil {
		return "", nil, false, err
	}
	var status string
	if markedProcedure || shape.Procedure != nil || shape.KnowledgeKind == "procedure" {
		ordinal, _ := r[1].(int64)
		k, err := s.adviceKnowledge(adviceCandidate{id: id, family: family, scope: scope, ordinal: ordinal, required: required, payload: payload, isProcedure: r[5] == true})
		if err != nil {
			return "", nil, false, err
		}
		if k.Review == nil || k.Revision.Procedure == nil {
			return "", nil, false, protocol.NewError("REVIEW_REQUIRED", "The stored procedure requires a complete reviewed revision.")
		}
		status = k.SupportStatus
	} else {
		status, err = s.revisionSupportStatus(scope, id, required)
	}
	if err != nil {
		return "", nil, false, err
	}
	err = material.record(map[string]any{"kind": "knowledge_revision", "id": id, "scope": scope, "knowledge_id": family, "revision": r[1],
		"lifecycle": r[2], "payload": json.RawMessage(payload), "required_support": required, "support_status": status, "supporting_evidence_ids": refs})
	return family, refs, more, err
}

func (s *Store) bundleReconciliation(scope, id string, material *relatedMaterial) ([]string, bool, error) {
	rows, err := s.query(`MATCH (r:Memory {scope:$scope,id:$id,memory_type:'reconciliation'})
-[edge:Evidence {scope:$scope}]->(m:Memory {scope:$scope})
WHERE edge.kind IN ['supporting_claim','contrary_claim'] RETURN DISTINCT r.text,r.source,r.status,r.review_outcome,
r.review_applies_when,r.review_rationale,r.review_author,r.review_superseding_side,edge.kind,m.id,m.memory_type,m.status ORDER BY edge.kind,m.id LIMIT 3;`, map[string]any{"scope": scope, "id": id})
	if err != nil {
		return nil, false, err
	}
	if len(rows) == 0 {
		return nil, false, errors.New("related review missing from snapshot")
	}
	r := rows[0]
	fields := map[string]any{"kind": "reconciliation", "id": id, "scope": scope, "text": r[0], "source": r[1], "status": r[2], "outcome": r[3], "applies_when": r[4], "rationale": r[5], "author": r[6], "superseding_side": r[7], "supporting_claim": nil, "contrary_claim": nil}
	if len(rows) > 2 || len(rows) == 2 && rows[0][8] == rows[1][8] {
		// A review has exactly one recorded claim per side. A malformed
		// historical graph cannot identify an authoritative pair of claims.
		return nil, true, material.record(fields)
	}
	var refs []string
	for _, row := range rows {
		side := row[8].(string)
		fields[side] = map[string]any{"id": row[9], "memory_type": row[10], "status": row[11]}
		if row[10] != "lesson_proposal" && row[10] != "lesson" && row[10] != "reconciliation" {
			refs = append(refs, row[9].(string))
		}
	}
	return refs, false, material.record(fields)
}

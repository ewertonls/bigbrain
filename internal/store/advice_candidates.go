package store

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const (
	adviceBatchSize       = 16
	adviceInspectionLimit = 128
	adviceConflictLimit   = 16
	adviceGraphSources    = 8
)

func adviceTerms(text string) []string {
	terms := words(strings.ToLower(text))
	slices.Sort(terms)
	return slices.Compact(terms)
}

// The packaged database does not require the optional JSON or FTS extensions.
// This rebuild runs in the same transaction as the v13 catalog/version change.
func (s *Store) backfillAdviceTerms() error {
	var cursor string
	for {
		rows, err := s.query("MATCH (v:LearningRevision) WHERE v.id>$cursor RETURN v.id,v.knowledge_id,v.scope,v.revision,v.payload ORDER BY v.id LIMIT 32;", map[string]any{"cursor": cursor})
		if err != nil {
			return err
		}
		for _, row := range rows {
			cursor = row[0].(string)
			family, _ := row[1].(string)
			scope, _ := row[2].(string)
			ordinal, _ := row[3].(int64)
			p, ok := decodeAdviceRevision(row[4], family, scope, ordinal)
			if !ok {
				continue
			}
			_, err := s.query("MATCH (v:LearningRevision {id:$id}) SET v.search_terms=coalesce(CAST($terms AS STRING[]),CAST([] AS STRING[]));", map[string]any{"id": cursor, "terms": evidenceParameter(adviceTerms(p.Statement))})
			if err != nil {
				return err
			}
		}
		if len(rows) < 32 {
			return nil
		}
	}
}

type adviceCandidate struct {
	id, family, scope string
	ordinal, overlap  int64
	payload, required any
	isProcedure       bool
	publicApproval    publicProcedureApproval
}

func decodeAdviceRevision(raw any, family, scope string, ordinal int64) (protocol.KnowledgeRevision, bool) {
	var v protocol.KnowledgeRevision
	text, ok := raw.(string)
	if ok && len(text) <= protocol.MaxLearningBytes && json.Unmarshal([]byte(text), &v) == nil && family != "" && ordinal > 0 &&
		v.KnowledgeID == family && v.Scope == scope && v.Revision == ordinal &&
		v.ContractVersion == 1 && v.Kind == "knowledge_revision" && v.Lifecycle == "qualified" && v.ValidateAdviceContent() == nil {
		if v.Procedure != nil {
			var exact protocol.KnowledgeRevision
			if protocol.DecodeLearningRequest(strings.NewReader(text), &exact) != nil {
				return protocol.KnowledgeRevision{Scope: scope, KnowledgeID: family, Revision: ordinal}, false
			}
		}
		if _, err := v.Review.Canonical(); err == nil {
			return v, true
		}
	}
	return protocol.KnowledgeRevision{Scope: scope, KnowledgeID: family, Revision: ordinal}, false
}

// Fail closed for one damaged import while preserving the rest of the page.
// Native query errors remain errors for the whole operation.
func (s *Store) adviceKnowledge(c adviceCandidate) (protocol.KnowledgeReadResult, error) {
	if c.scope == "global" && (c.isProcedure || c.publicApproval.present || c.publicApproval.conflicting) {
		return publicProcedureRead(c, "qualified"), nil
	}
	v, ok := decodeAdviceRevision(c.payload, c.family, c.scope, c.ordinal)
	if ok && (v.Procedure != nil) != c.isProcedure {
		return protocol.KnowledgeReadResult{Revision: protocol.KnowledgeRevision{Scope: c.scope, KnowledgeID: c.family, Revision: c.ordinal}}, nil
	}
	k := protocol.KnowledgeReadResult{Revision: v}
	if !ok {
		return k, nil
	}
	if c.scope == "global" {
		if c.required == int64(0) {
			public, err := json.Marshal(v.Review)
			k.Review = public
			k.SupportStatus = "current"
			return k, err
		}
		return k, nil
	}
	rows, err := s.query(`MATCH (review:LearningReview {scope:$scope,id:$id,decision:'accept'})
RETURN CASE WHEN size(review.payload)<=65536 THEN review.payload ELSE NULL END,
CASE WHEN size(review.procedure_digest)=64 THEN review.procedure_digest ELSE NULL END,
review.procedure_digest IS NOT NULL;`, map[string]any{"id": c.id, "scope": c.scope})
	if err != nil || len(rows) != 1 {
		return k, err
	}
	if rows[0][2] != c.isProcedure {
		return k, nil
	}
	payload, _ := rows[0][0].(string)
	var grant protocol.QualificationReview
	if json.Unmarshal([]byte(payload), &grant) != nil || grant.ID != c.id || grant.Scope != c.scope || grant.AllowedScope != c.scope || grant.ReviewAttribution != v.Review ||
		grant.Decision != "accept" || (grant.ReviewerOrigin != "human" && grant.ReviewerOrigin != "authorized_agent") || !slices.Contains(grant.AllowedKinds, v.KnowledgeKind) {
		return k, nil
	}
	if c.isProcedure {
		// Reject missing/unknown approval fields as well as a well-formed
		// replacement of either side of the original acceptance.
		if protocol.DecodeLearningRequest(strings.NewReader(payload), &grant) != nil {
			return k, nil
		}
		digest, err := procedureReviewDigest(v, grant)
		if err != nil || digest != rows[0][1] {
			return k, nil
		}
	}
	k.Review = json.RawMessage(payload)
	k.SupportStatus, err = s.revisionSupportStatus(c.scope, c.id, c.required)
	return k, err
}

func (s *Store) advicePage(r protocol.TaskAdviceRequest, terms []string, skip, limit int, procedures bool) ([]adviceCandidate, error) {
	params := scopeParameters(r.Scope, r.IncludeGlobal)
	params["procedures"] = procedures
	// The native binding cannot encode an empty list. An empty string is
	// never a term emitted by words(), so it contributes zero overlaps.
	if len(terms) == 0 {
		terms = []string{""}
	}
	params["terms"], params["skip"], params["limit"] = terms, int64(skip), int64(limit)
	// Both arrays contain distinct words. Their combined size minus the
	// union size is exactly the count of shared terms. Keep zero-overlap
	// rows for semantic matches or a directly supporting local observation.
	rows, err := s.query(`MATCH (v:LearningRevision {lifecycle:'qualified'}),(h:LearningHead)
WHERE v.scope IN [$scope,$extraScope] AND h.scope=v.scope AND h.knowledge_id=v.knowledge_id AND h.revision=v.revision
AND ($procedures OR NOT coalesce(v.is_procedure,false)) AND v.search_terms IS NOT NULL AND (v.scope='global' OR EXISTS {
 MATCH (review:LearningReview {scope:$scope,decision:'accept'}) WHERE review.id=v.id })
`+publicApprovalMatch+` WITH v,pub,shadow WHERE $procedures OR (pub.id IS NULL AND shadow.id IS NULL) RETURN v.id,v.knowledge_id,v.scope,v.revision,
size(v.search_terms)+size(CAST($terms AS STRING[]))-list_unique(list_concat(v.search_terms,CAST($terms AS STRING[]))) AS overlap,CASE WHEN size(v.payload)<=65536 THEN v.payload ELSE NULL END,v.required_support,coalesce(v.is_procedure,false)`+publicApprovalColumns+
		` ORDER BY overlap DESC,v.knowledge_id,v.revision SKIP $skip LIMIT $limit;`, params)
	if err != nil {
		return nil, err
	}
	page := make([]adviceCandidate, len(rows))
	for i, row := range rows {
		page[i] = adviceCandidate{id: row[0].(string), family: row[1].(string), scope: row[2].(string), ordinal: row[3].(int64), overlap: row[4].(int64), payload: row[5], required: row[6], isProcedure: row[7] == true, publicApproval: approvalColumns(row[8:])}
	}
	return page, nil
}

// An eligible local revision can cite an original phrased in the user's
// vocabulary. Bound this optional one-hop signal before transferring text.
func (s *Store) adviceGraphMatch(c adviceCandidate, terms map[string]bool) (match, limited bool, err error) {
	rows, err := s.query(`MATCH (v:LearningRevision {scope:$scope,id:$id})-[link:LearningSupport {scope:$scope}]->(m:Memory {scope:$scope,status:'active'})
RETURN DISTINCT m.id,m.text ORDER BY m.id LIMIT 9;`, map[string]any{"scope": c.scope, "id": c.id})
	if err != nil {
		return false, false, err
	}
	for _, row := range rows[:min(len(rows), adviceGraphSources)] {
		if text, ok := row[1].(string); ok {
			for _, word := range words(strings.ToLower(text)) {
				if terms[word] {
					return true, false, nil
				}
			}
		}
	}
	return false, len(rows) > adviceGraphSources, nil
}

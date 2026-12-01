package store

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) SubmitLearning(request protocol.LearningSubmitRequest) (protocol.WriteResult, error) {
	if request.KnowledgeKind == "procedure" || request.Procedure != nil {
		return protocol.WriteResult{}, protocol.NewError("INVALID_REQUEST", "Submit structured procedures through procedure-submit-v1.")
	}
	return s.submitCandidate("learning-submit-v1", request)
}

func (s *Store) SubmitProcedure(request protocol.LearningSubmitRequest) (protocol.WriteResult, error) {
	if request.KnowledgeKind != "procedure" || request.Procedure == nil {
		return protocol.WriteResult{}, protocol.NewError("INVALID_REQUEST", "procedure-submit-v1 requires a structured procedure candidate.")
	}
	return s.submitCandidate("procedure-submit-v1", request)
}

func (s *Store) submitCandidate(operation string, request protocol.LearningSubmitRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write(operation, r.Scope, r.Key, "", body, func(id string) error {
		if err := s.checkCandidateSources(r); err != nil {
			return err
		}
		record := r.Record(id)
		if _, err := protocol.CanonicalLearningJSON(record); err != nil {
			return err
		}
		// Incident edges own both reference sets. Detaching a source must not
		// leave its old ID in a private payload beside the retained tombstone.
		record.SupportingEvidenceIDs, record.ContraryEvidenceIDs = []string{}, []string{}
		payload, err := protocol.CanonicalLearningJSON(record)
		if err != nil {
			return err
		}
		condition, err := protocol.CanonicalLearningJSON(r.AppliesWhen)
		if err != nil {
			return err
		}
		at := time.Now().UTC().Format(time.RFC3339Nano)
		_, err = s.query(`CREATE (:Memory {id:$id,scope:$scope,text:$text,source:$source,recorded_at:$at,
memory_type:'lesson_proposal',status:'active',proposal_origin:'structured',proposal_producer:$producer,
proposal_applies_when:$condition,proposal_rationale:$rationale,candidate_payload:$payload,
candidate_experience_id:$experience,candidate_support_count:$supportCount,candidate_contrary_count:$contraryCount});`,
			map[string]any{"id": id, "scope": r.Scope, "text": r.Statement, "source": r.Producer.Source, "at": at,
				"producer": r.Producer.Agent, "condition": string(condition), "rationale": r.Rationale, "payload": string(payload),
				"experience": r.ExperienceID, "supportCount": int64(len(r.SupportingEvidenceIDs)), "contraryCount": int64(len(r.ContraryEvidenceIDs))})
		if err != nil {
			return err
		}
		for _, refs := range []struct {
			kind string
			ids  []string
		}{{"derived_from", r.SupportingEvidenceIDs}, {"contrary_evidence", r.ContraryEvidenceIDs}} {
			if len(refs.ids) == 0 {
				continue
			}
			rows, err := s.query(originalEvidence+`
WITH e MATCH (p:Memory {id:$id,scope:$scope})
CREATE (p)-[:Evidence {id:CAST(gen_random_uuid() AS STRING),scope:$scope,kind:$kind,
weight:1.0,source:$source,created_at:$at,activation_count:0}]->(e)
RETURN count(*);`, map[string]any{"ids": refs.ids, "scope": r.Scope, "id": id, "kind": refs.kind, "source": r.Producer.Source, "at": at})
			if err != nil {
				return err
			}
			if len(rows) != 1 || rows[0][0] != int64(len(refs.ids)) {
				return unavailableEvidence()
			}
		}
		return nil
	})
}

// Resolve visibility before reporting material changes. Rebuild the scoped
// snapshot inside the receipt transaction so review cannot race admission.
func (s *Store) checkCandidateSources(r protocol.LearningSubmitRequest) error {
	ids := slices.Concat(r.SupportingEvidenceIDs, r.ContraryEvidenceIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	rows, err := s.query(`UNWIND CAST($ids AS STRING[]) AS sourceID MATCH (m:Memory {id:sourceID,scope:$scope})
RETURN m.id,m.status,m.memory_type,m.evidence_origin,
EXISTS { MATCH (episode:LearningExperience {scope:$scope}) WHERE episode.id=m.id };`, map[string]any{"ids": ids, "scope": r.Scope})
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return unavailableEvidence()
	}
	originalSupport := false
	for _, row := range rows {
		if row[1] != "active" {
			return protocol.NewError("STALE_SNAPSHOT", "A cited source is no longer active. Prepare again with current evidence.")
		}
		if row[2] == "lesson_proposal" || row[2] == "lesson" || row[2] == "reconciliation" || row[4] == true {
			return protocol.NewError("INVALID_REQUEST", "Cite the original evidence records from the prepared bundle.")
		}
		if row[3] != "agent_summary" && slices.Contains(r.SupportingEvidenceIDs, row[0].(string)) {
			originalSupport = true
		}
	}
	if !originalSupport {
		return protocol.NewError("INVALID_REQUEST", "A generated summary needs an original supporting observation.")
	}
	bundle, err := s.PrepareLearning(protocol.LearningPrepareRequest{ExperienceID: r.ExperienceID, Scope: r.Scope, Base: r.Base})
	if err != nil {
		return err
	}
	if bundle.Truncated || bundle.SourceSnapshot != r.SourceSnapshot {
		return protocol.NewError("STALE_SNAPSHOT", "Prepare a complete bundle from the current sources and resubmit against its snapshot.")
	}
	inBundle := map[string]bool{}
	for _, raw := range bundle.Records {
		var item struct{ Kind, ID, Status string }
		if err := json.Unmarshal(raw, &item); err != nil {
			return err
		}
		switch item.Kind {
		case "experience":
			if item.ID == r.ExperienceID && item.Status != "active" {
				return protocol.NewError("STALE_SNAPSHOT", "The selected experience is no longer active.")
			}
		case "evidence":
			if item.Status == "active" {
				inBundle[item.ID] = true
			}
		}
	}
	for _, id := range ids {
		if !inBundle[id] {
			return protocol.NewError("INVALID_REQUEST", "Each cited original must belong to the prepared bundle.")
		}
	}
	return nil
}

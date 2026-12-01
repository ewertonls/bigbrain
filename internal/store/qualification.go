package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) QualifyKnowledge(request protocol.KnowledgeQualifyRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("knowledge-qualify-v1", r.Scope, r.Key, "", body, func(id string) error {
		candidate, err := s.candidateHistory(r.Scope, r.ProposalID, false)
		if err != nil {
			return err
		}
		grant, err := s.assistedGrant(r.Scope, r.Reviewer, r.PolicyVersion, candidate.KnowledgeKind)
		if err != nil {
			return err
		}
		var current any
		if len(candidate.Reviews) != 0 {
			current = candidate.Reviews[0].ID
		}
		if current != stringParameter(r.ExpectedReviewID) {
			return protocol.NewError("STALE_REVISION", "Refresh the candidate's latest review before recording this decision.")
		}
		if candidate.Status != "active" || candidate.Lifecycle == "qualified" {
			return protocol.NewError("REVIEW_REQUIRED", "Review an active candidate that has not already been qualified.")
		}
		if candidate.SourceSnapshot != r.SourceSnapshot {
			return protocol.NewError("STALE_SNAPSHOT", "Use the candidate's recorded source snapshot.")
		}
		var revision protocol.KnowledgeRevision
		if r.Decision == "accept" {
			if current != nil || candidate.Base != nil {
				return protocol.NewError("REVIEW_REQUIRED", "First qualification requires an unreviewed candidate without a revision base.")
			}
			if err := s.checkQualification(candidate, bundleSelection{excludeCandidate: candidate.ID}); err != nil {
				return err
			}
			if _, err := s.query("CREATE (:LearningHead {knowledge_id:$id,scope:$scope,revision:1});", map[string]any{"id": id, "scope": r.Scope}); err != nil {
				return err
			}
			revision = candidateRevision(candidate, id, 1, r.ReviewAttribution)
			if err := s.createKnowledgeRevision(id, revision, candidate); err != nil {
				return err
			}
		}
		event := qualificationEvent(id, grant, r.ReviewAttribution, r.Decision, r.Rationale, r.SourceSnapshot)
		return s.saveQualificationReview(event, candidate.ID, current, true, revision)
	})
}

func qualificationEvent(id string, grant reviewGrant, review protocol.ReviewAttribution, decision, rationale, snapshot string) protocol.QualificationReview {
	return protocol.QualificationReview{ID: id, Scope: grant.Scope, Decision: decision, Rationale: rationale,
		ReviewAttribution: review, SourceSnapshot: snapshot, AllowedScope: grant.Scope,
		ReviewerOrigin: grant.ReviewerOrigin, AllowedKinds: grant.KnowledgeKinds}
}

// Hash each bounded canonical record independently. Fixed-width digests bind
// the revision first, then the original approval before any graph references
// are resolved or redacted.
func procedureReviewDigest[T protocol.QualificationReview | protocol.ReviewAttribution](v protocol.KnowledgeRevision, approval T) (string, error) {
	revision, err := protocol.CanonicalLearningJSON(v)
	if err != nil {
		return "", err
	}
	review, err := protocol.CanonicalLearningJSON(approval)
	if err != nil {
		return "", err
	}
	left, right := sha256.Sum256(revision), sha256.Sum256(review)
	hash := sha256.New()
	hash.Write(left[:])
	hash.Write(right[:])
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *Store) saveQualificationReview(event protocol.QualificationReview, proposal string, previous any, advanceCandidate bool, revision protocol.KnowledgeRevision) error {
	// Graph-owned proposal and predecessor references can be redacted on
	// deletion. Preserve the grant and decision in the immutable payload.
	payload, err := protocol.CanonicalLearningJSON(event)
	if err != nil {
		return err
	}
	var digest any
	if revision.Procedure != nil {
		digest, err = procedureReviewDigest(revision, event)
		if err != nil {
			return err
		}
	}
	_, err = s.query(`CREATE (:LearningReview {id:$id,scope:$scope,proposal_id:$proposal,previous_id:$previous,decision:$decision,payload:$payload,recorded_at:$at,procedure_digest:$digest});`,
		map[string]any{"id": event.ID, "scope": event.Scope, "proposal": proposal, "decision": event.Decision,
			"at": time.Now().UTC().Format(time.RFC3339Nano), "payload": string(payload), "previous": previous, "digest": digest})
	if err != nil || !advanceCandidate {
		return err
	}
	_, err = s.query("MATCH (p:Memory {scope:$scope,id:$proposal}) SET p.candidate_review_id=$id;",
		map[string]any{"scope": event.Scope, "proposal": proposal, "id": event.ID})
	return err
}

func (s *Store) checkQualification(c *protocol.CandidateHistory, selection bundleSelection) error {
	_, err := s.qualifiedSourceSnapshot(c, selection, c.SourceSnapshot)
	return err
}

// The first review compares the frozen proposal snapshot. A separate
// publication review prepares the current material and freezes a new digest.
func (s *Store) qualifiedSourceSnapshot(c *protocol.CandidateHistory, selection bundleSelection, expectedSnapshot string) (string, error) {
	if c.ExperienceID == nil || int64(len(c.SupportingEvidenceIDs)) != c.RequiredSupportCount ||
		int64(len(c.ContraryEvidenceIDs)) != c.RequiredContraryCount {
		return "", protocol.NewError("STALE_SNAPSHOT", "The candidate has lost its source experience or one of its citations.")
	}
	// Reuse the submission contract to recheck the complete stored claim,
	// including typed conditions and an actual verification recipe.
	proposal := protocol.LearningSubmitRequest{Key: "_", ExperienceID: *c.ExperienceID, KnowledgeProposal: c.KnowledgeProposal}
	if err := proposal.Validate(); err != nil {
		return "", protocol.NewError("REVIEW_REQUIRED", "The candidate needs valid applicability, evidence and a verification recipe.")
	}
	// Direct disputes and supersession can name the candidate itself, which
	// did not yet exist in the pre-submission bundle.
	claims := slices.Concat(c.SupportingEvidenceIDs, c.ContraryEvidenceIDs, []string{c.ID})
	positive := append(slices.Clone(c.SupportingEvidenceIDs), c.ID)
	rows, err := s.query(`MATCH (review:Memory {scope:$scope,memory_type:'reconciliation',status:'active'})
-[edge:Evidence {scope:$scope}]->(claim:Memory {scope:$scope,status:'active'})
WHERE claim.id IN CAST($claims AS STRING[]) AND edge.kind IN ['supporting_claim','contrary_claim']
AND (review.review_outcome='disputed' OR (claim.id IN CAST($positive AS STRING[]) AND review.review_outcome='supersedes'
 AND ((review.review_superseding_side='supporting' AND edge.kind='contrary_claim')
   OR (review.review_superseding_side='contrary' AND edge.kind='supporting_claim'))))
RETURN review.id LIMIT 1;`, map[string]any{"scope": c.Scope, "claims": claims, "positive": positive})
	if err != nil {
		return "", err
	}
	if len(rows) != 0 {
		return "", protocol.NewError("REVIEW_REQUIRED", "A recorded dispute or superseding claim requires resolution before qualification.")
	}
	bundle, err := s.prepareLearning(protocol.LearningPrepareRequest{Scope: c.Scope, ExperienceID: *c.ExperienceID, Base: c.Base}, selection)
	if err != nil {
		return "", err
	}
	if bundle.Truncated || expectedSnapshot != "" && bundle.SourceSnapshot != expectedSnapshot {
		return "", protocol.NewError("STALE_SNAPSHOT", "The original material changed. Prepare current evidence for a new candidate.")
	}
	// A partial or legacy association cannot turn an intended task goal into
	// an observation. Only emitted, current originals may support a revision.
	current := map[string]bool{}
	observations := false
	for _, raw := range bundle.Records {
		var item struct{ Kind, ID, Status, Origin string }
		if err := json.Unmarshal(raw, &item); err != nil {
			return "", err
		}
		if item.Kind == "experience" && item.ID == *c.ExperienceID && item.Status != "active" {
			return "", protocol.NewError("STALE_SNAPSHOT", "The source experience is no longer active.")
		}
		if item.Kind == "evidence" && item.Status == "active" {
			current[item.ID] = true
			if item.Origin != "agent_summary" && slices.Contains(c.SupportingEvidenceIDs, item.ID) {
				observations = true
			}
		}
	}
	for _, id := range slices.Concat(c.SupportingEvidenceIDs, c.ContraryEvidenceIDs) {
		if !current[id] {
			return "", protocol.NewError("STALE_SNAPSHOT", "A cited original is no longer current in the source bundle.")
		}
	}
	if !observations {
		return "", protocol.NewError("REVIEW_REQUIRED", "At least one original supporting observation is required.")
	}
	return bundle.SourceSnapshot, nil
}

func candidateRevision(c *protocol.CandidateHistory, family string, ordinal int64, review protocol.ReviewAttribution) protocol.KnowledgeRevision {
	return protocol.KnowledgeRevision{ContractVersion: 1, Kind: "knowledge_revision", KnowledgeID: family, Revision: ordinal,
		Scope: c.Scope, KnowledgeKind: c.KnowledgeKind, Lifecycle: "qualified", Statement: c.Statement, AppliesWhen: c.AppliesWhen,
		ExcludedWhen: c.ExcludedWhen, VerificationRecipe: c.VerificationRecipe, Procedure: c.Procedure, ApprovedSource: c.Producer.Source, Review: review}
}

func (s *Store) createKnowledgeRevision(id string, revision protocol.KnowledgeRevision, candidate *protocol.CandidateHistory) error {
	raw, err := protocol.CanonicalLearningJSON(revision)
	if err != nil {
		return err
	}
	sources := candidate.SupportingEvidenceIDs
	count := int64(len(sources))
	_, err = s.query(`CREATE (:LearningRevision {id:$id,knowledge_id:$family,scope:$scope,revision:$ordinal,lifecycle:'qualified',required_support:$count,payload:$payload,
is_procedure:$procedure,search_terms:coalesce(CAST($terms AS STRING[]),CAST([] AS STRING[]))});`,
		map[string]any{"id": id, "family": revision.KnowledgeID, "scope": revision.Scope, "ordinal": revision.Revision,
			"count": count, "payload": string(raw), "procedure": revision.Procedure != nil, "terms": evidenceParameter(adviceTerms(revision.Statement))})
	if err != nil {
		return err
	}
	rows, err := s.query(originalEvidence+`
WITH e MATCH (v:LearningRevision {id:$id,scope:$scope}) CREATE (v)-[:LearningSupport {scope:$scope}]->(e)
RETURN count(*);`, map[string]any{"id": id, "scope": revision.Scope, "ids": sources})
	if err != nil {
		return err
	}
	if len(rows) != 1 || rows[0][0] != count {
		return protocol.NewError("STALE_SNAPSHOT", "The complete supporting evidence must be present to qualify this candidate.")
	}
	assessments, err := s.materialAssessments(candidate, "")
	if errors.Is(err, errUnknownMaterial) {
		return protocol.NewError("STALE_SNAPSHOT", "The original assessment evidence cannot be verified. Review a new assessment first.")
	}
	if err != nil {
		return err
	}
	if err := s.saveMaterialDependencies(candidate, id, assessments, true); err != nil {
		return err
	}
	status, err := s.revisionSupportStatus(candidate.Scope, id, count)
	if err != nil {
		return err
	}
	if status != "current" {
		return protocol.NewError("STALE_SNAPSHOT", "The reviewed evidence must still support the complete material assessment.")
	}
	return nil
}

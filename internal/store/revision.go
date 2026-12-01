package store

import (
	"math"
	"reflect"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// The daemon serializes writers. The head comparison, source recheck, review,
// new ordinal and receipt all share the same LadybugDB transaction.
func (s *Store) ReviseKnowledge(request protocol.KnowledgeReviseRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("knowledge-revise-v1", r.Scope, r.Key, "", body, func(id string) error {
		base := protocol.KnowledgeBase{KnowledgeID: r.KnowledgeID, ExpectedRevision: r.ExpectedRevision}
		if err := s.checkAdvancingHead(r.Scope, base); err != nil {
			return err
		}
		head, err := s.reviewedRevisionForChange(r.Scope, base, "qualified")
		if err != nil {
			return err
		}
		if err := s.checkRevisionConflicts(head.revision, false); err != nil {
			return err
		}
		candidate, err := s.revisionCandidate(r, base)
		if err != nil {
			return err
		}
		if candidate.KnowledgeKind != head.revision.KnowledgeKind {
			return protocol.NewError("REVIEW_REQUIRED", "A revision must retain its reviewed family's knowledge kind.")
		}
		grant, err := s.assistedGrant(r.Scope, r.Review.Reviewer, r.Review.PolicyVersion, candidate.KnowledgeKind)
		if err != nil {
			return err
		}
		// A replacement's prepared bundle predates submission of the candidate
		// itself. A restore uses a fresh bundle containing the earlier proposal.
		selection := bundleSelection{restoreRevision: r.RevertRevision}
		if r.ProposalID != nil {
			selection.excludeCandidate = candidate.ID
		}
		if err := s.checkQualification(candidate, selection); err != nil {
			return err
		}
		revision := candidateRevision(candidate, r.KnowledgeID, r.ExpectedRevision+1, r.Review)
		revision.RevertRevision = r.RevertRevision
		if err := s.createKnowledgeRevision(id, revision, candidate); err != nil {
			return err
		}
		// The revise contract records review attribution. Any rationale on
		// the proposal belongs to its producer.
		event := qualificationEvent(id, grant, r.Review, "accept", "", r.SourceSnapshot)
		if err := s.saveQualificationReview(event, candidate.ID, nil, r.ProposalID != nil, revision); err != nil {
			return err
		}
		params := map[string]any{"scope": r.Scope, "family": r.KnowledgeID, "previous": r.ExpectedRevision, "next": revision.Revision, "id": head.id}
		rows, err := s.query(`MATCH (h:LearningHead {scope:$scope,knowledge_id:$family,revision:$previous}),
(v:LearningRevision {scope:$scope,id:$id,revision:$previous,lifecycle:'qualified'})
SET h.revision=$next,v.lifecycle='superseded' RETURN h.revision;`, params)
		if err == nil && (len(rows) != 1 || rows[0][0] != revision.Revision) {
			return protocol.NewError("STALE_REVISION", "The reviewed head could not be advanced.")
		}
		return err
	})
}

// PrepareRestore includes the target ordinal's own proposal, citations and
// review even when the current head draws on a completely different episode.
func (s *Store) PrepareRestore(r protocol.KnowledgeRestorePrepareRequest) (protocol.LearningPrepareResult, error) {
	var result protocol.LearningPrepareResult
	if err := r.Validate(); err != nil {
		return result, err
	}
	base := protocol.KnowledgeBase{KnowledgeID: r.KnowledgeID, ExpectedRevision: r.ExpectedRevision}
	if err := s.checkAdvancingHead(r.Scope, base); err != nil {
		return result, err
	}
	earlier := protocol.KnowledgeBase{KnowledgeID: r.KnowledgeID, ExpectedRevision: r.RevertRevision}
	old, err := s.reviewedRevisionForChange(r.Scope, earlier, "superseded")
	if err != nil {
		return result, err
	}
	if old.proposal == "" {
		return result, protocol.NewError("STALE_SNAPSHOT", "The earlier revision has lost its source proposal.")
	}
	c, err := s.candidateHistory(r.Scope, old.proposal, false)
	if err != nil {
		return result, err
	}
	if c.ExperienceID == nil {
		return result, protocol.NewError("STALE_SNAPSHOT", "The historical source experience is no longer available.")
	}
	return s.prepareLearning(protocol.LearningPrepareRequest{Scope: r.Scope, ExperienceID: *c.ExperienceID, Base: &base},
		bundleSelection{restoreRevision: &r.RevertRevision})
}

func (s *Store) checkExpectedHead(scope string, base protocol.KnowledgeBase) error {
	rows, err := s.query("MATCH (h:LearningHead {scope:$scope,knowledge_id:$family}) RETURN h.revision;",
		map[string]any{"scope": scope, "family": base.KnowledgeID})
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return missingBundleBase()
	}
	if rows[0][0] != base.ExpectedRevision {
		return protocol.NewError("STALE_REVISION", "Refresh the current head before preparing a new revision.")
	}
	return nil
}

func (s *Store) checkAdvancingHead(scope string, base protocol.KnowledgeBase) error {
	if err := s.checkExpectedHead(scope, base); err != nil {
		return err
	}
	if base.ExpectedRevision == math.MaxInt64 {
		return protocol.NewError("STALE_REVISION", "This knowledge family has reached its highest revision.")
	}
	return nil
}

type reviewedChangeBase struct {
	id, proposal, supportStatus string
	revision                    protocol.KnowledgeRevision
}

func (s *Store) reviewedRevisionForChange(scope string, base protocol.KnowledgeBase, lifecycle string) (reviewedChangeBase, error) {
	var result reviewedChangeBase
	rows, err := s.query(`MATCH (v:LearningRevision {scope:$scope,knowledge_id:$family,revision:$ordinal})
OPTIONAL MATCH (review:LearningReview {scope:$scope,decision:'accept'}) WHERE review.id=v.id
`+publicApprovalMatch+`RETURN v.id,v.lifecycle,v.payload,v.required_support,review.proposal_id,coalesce(v.is_procedure,false)`+publicApprovalColumns+";",
		map[string]any{"scope": scope, "family": base.KnowledgeID, "ordinal": base.ExpectedRevision})
	if err != nil {
		return result, err
	}
	if len(rows) != 1 {
		return result, missingBundleBase()
	}
	row := rows[0]
	result.id, _ = row[0].(string)
	result.proposal, _ = row[4].(string)
	// Use the same payload and historical grant checks that protect advice.
	k, err := s.adviceKnowledge(adviceCandidate{id: result.id, scope: scope, family: base.KnowledgeID,
		ordinal: base.ExpectedRevision, payload: row[2], required: row[3], isProcedure: row[5] == true, publicApproval: approvalColumns(row[6:])})
	if err != nil {
		return result, err
	}
	if row[1] != lifecycle || k.Review == nil || result.id == "" {
		return result, protocol.NewError("REVIEW_REQUIRED", "A complete qualified revision and its recorded approval are required.")
	}
	result.revision, result.supportStatus = k.Revision, k.SupportStatus
	return result, nil
}

func (s *Store) revisionCandidate(r protocol.KnowledgeReviseRequest, base protocol.KnowledgeBase) (*protocol.CandidateHistory, error) {
	if r.ProposalID != nil {
		c, err := s.candidateHistory(r.Scope, *r.ProposalID, false)
		if err != nil {
			return nil, err
		}
		if c.Status != "active" || c.Lifecycle != "candidate" || c.Base == nil || c.Base.KnowledgeID != r.KnowledgeID {
			return nil, protocol.NewError("REVIEW_REQUIRED", "Review an active, pending candidate prepared for this family.")
		}
		if c.Base.ExpectedRevision != r.ExpectedRevision {
			return nil, protocol.NewError("STALE_REVISION", "Prepare a new candidate against the current revision.")
		}
		if c.SourceSnapshot != r.SourceSnapshot {
			return nil, protocol.NewError("STALE_SNAPSHOT", "Use the source snapshot of the reviewed proposal.")
		}
		return c, nil
	}

	earlier := protocol.KnowledgeBase{KnowledgeID: r.KnowledgeID, ExpectedRevision: *r.RevertRevision}
	old, err := s.reviewedRevisionForChange(r.Scope, earlier, "superseded")
	if err != nil {
		return nil, err
	}
	c, err := s.reviewedOriginCandidate(old, false)
	if err != nil {
		return nil, err
	}
	c.Base, c.SourceSnapshot = &base, r.SourceSnapshot
	return c, nil
}

// Recover the exact proposal and supporting originals for an approved
// revision, including one which was restored from an earlier ordinal.
func (s *Store) reviewedOriginCandidate(origin reviewedChangeBase, includeGlobal bool) (*protocol.CandidateHistory, error) {
	if origin.supportStatus != "current" || origin.proposal == "" {
		return nil, protocol.NewError("STALE_SNAPSHOT", "The revision requires its original proposal and current support.")
	}
	if err := s.checkRevisionConflicts(origin.revision, includeGlobal); err != nil {
		return nil, err
	}
	c, err := s.candidateHistory(origin.revision.Scope, origin.proposal, false)
	if err != nil {
		return nil, err
	}
	// The payload supplies the earlier content and the proposal supplies the
	// source episode and citations. Require those two records to still agree.
	approved := candidateRevision(c, origin.revision.KnowledgeID, origin.revision.Revision, origin.revision.Review)
	approved.RevertRevision = origin.revision.RevertRevision
	if c.Status != "active" || c.Lifecycle != "qualified" || !reflect.DeepEqual(approved, origin.revision) {
		return nil, protocol.NewError("REVIEW_REQUIRED", "The original proposal and approved revision must agree.")
	}
	rows, err := s.query(`MATCH (v:LearningRevision {scope:$scope,id:$id})-[:LearningSupport {scope:$scope}]->(e:Memory {scope:$scope})
RETURN DISTINCT e.id ORDER BY e.id LIMIT 101;`, map[string]any{"scope": origin.revision.Scope, "id": origin.id})
	if err != nil {
		return nil, err
	}
	if !slices.EqualFunc(rows, c.SupportingEvidenceIDs, func(row []any, id string) bool { return row[0] == id }) {
		return nil, protocol.NewError("STALE_SNAPSHOT", "The original supporting observations must still match the reviewed revision.")
	}
	return c, nil
}

func (s *Store) checkRevisionConflicts(v protocol.KnowledgeRevision, includeGlobal bool) error {
	conflicts, limited, err := s.reviewConflicts(v, protocol.TaskAdviceRequest{Scope: v.Scope, IncludeGlobal: includeGlobal}, adviceConflictLimit, forRevisionChange)
	if err != nil {
		return err
	}
	if limited || len(conflicts) != 0 {
		return protocol.NewError("REVIEW_REQUIRED", "Resolve visible revision conflicts before approving this change.")
	}
	return nil
}

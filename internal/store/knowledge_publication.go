package store

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func (s *Store) PreviewKnowledgePublication(request protocol.KnowledgePublicationPreviewRequest) (protocol.KnowledgePublicationPreviewResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.KnowledgePublicationPreviewResult{}, err
	}
	result, _, err := s.publicationPreview(r)
	return result, err
}

// The material and its origin ID stay in the project. Only the digest binds
// the frozen public fields to the specific material inspected by the reviewer.
func (s *Store) publicationPreview(r protocol.KnowledgePublicationPreviewRequest) (protocol.KnowledgePublicationPreviewResult, string, error) {
	var result protocol.KnowledgePublicationPreviewResult
	base := protocol.KnowledgeBase{KnowledgeID: r.KnowledgeID, ExpectedRevision: r.ExpectedRevision}
	if err := s.checkExpectedHead(r.Scope, base); err != nil {
		return result, "", err
	}
	origin, err := s.reviewedRevisionForChange(r.Scope, base, "qualified")
	if err != nil {
		return result, "", err
	}
	if origin.revision.KnowledgeKind != r.PublicFields.KnowledgeKind {
		return result, "", protocol.NewError("REVIEW_REQUIRED", "The public projection must retain the reviewed knowledge kind.")
	}
	c, err := s.reviewedOriginCandidate(origin, true)
	if err != nil {
		return result, "", err
	}
	c.Base = &base
	material, err := s.qualifiedSourceSnapshot(c, bundleSelection{publication: true}, "")
	if err != nil {
		return result, "", err
	}
	public, err := protocol.CanonicalLearningJSON(r.PublicFields)
	if err != nil {
		return result, "", err
	}
	input := append([]byte("knowledge-publish-v1\n"+material+"\n"), public...)
	digest := sha256.Sum256(input)
	result = protocol.KnowledgePublicationPreviewResult{KnowledgeID: r.KnowledgeID, ExpectedRevision: r.ExpectedRevision,
		SourceSnapshot: hex.EncodeToString(digest[:]), PublicFields: r.PublicFields}
	return result, origin.id, nil
}

func (s *Store) PublishKnowledge(request protocol.KnowledgePublishRequest) (protocol.WriteResult, error) {
	r, err := request.Canonical()
	if err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("knowledge-publish-v1", r.Scope, r.Key, "", body, func(id string) error {
		preview, originID, err := s.publicationPreview(r.PreviewRequest())
		if err != nil {
			return err
		}
		if preview.SourceSnapshot != r.SourceSnapshot {
			return protocol.NewError("STALE_SNAPSHOT", "Preview the current origin and exact public fields before publishing.")
		}
		f := preview.PublicFields
		if _, err := s.publicationGrant(r.Scope, f.Review.Reviewer, f.Review.PolicyVersion, f.KnowledgeKind); err != nil {
			return err
		}
		// The global record has its own identity. Build its contents only
		// from explicitly approved public fields and public metadata.
		revision := protocol.KnowledgeRevision{ContractVersion: 1, Kind: "knowledge_revision", KnowledgeID: id,
			Revision: 1, Scope: "global", Lifecycle: "qualified", KnowledgeKind: f.KnowledgeKind, Statement: f.Statement,
			AppliesWhen: f.AppliesWhen, ExcludedWhen: f.ExcludedWhen, VerificationRecipe: f.VerificationRecipe,
			ApprovedSource: f.ApprovedSource, Review: f.Review}
		raw, err := protocol.CanonicalLearningJSON(revision)
		if err != nil {
			return err
		}
		rows, err := s.query(`MATCH (origin:LearningRevision {id:$origin,scope:$scope,knowledge_id:$family,revision:$ordinal,lifecycle:'qualified'})
CREATE (:LearningHead {scope:'global',knowledge_id:$id,revision:1}),
(public:LearningRevision {id:$id,knowledge_id:$id,scope:'global',revision:1,lifecycle:'qualified',required_support:0,
payload:$payload,search_terms:coalesce(CAST($terms AS STRING[]),CAST([] AS STRING[]))}),
(public)-[:LearningPublication {scope:$scope}]->(origin)
RETURN public.id;`, map[string]any{"origin": originID, "scope": r.Scope, "family": r.KnowledgeID, "ordinal": r.ExpectedRevision,
			"id": id, "payload": string(raw), "terms": evidenceParameter(adviceTerms(f.Statement))})
		if err == nil && (len(rows) != 1 || rows[0][0] != id) {
			return protocol.NewError("STALE_REVISION", "The reviewed origin revision is no longer available.")
		}
		return err
	})
}

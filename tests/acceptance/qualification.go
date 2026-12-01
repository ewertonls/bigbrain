package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func verifyAssistedQualification(c cli, faultBinary, candidate, snapshot, source string) {
	r := protocol.KnowledgeQualifyRequest{
		Key: "qualify", Scope: "project:A", ProposalID: candidate, SourceSnapshot: snapshot,
		Decision: "accept", Rationale: "The recovered run directly checked the packaged resource.",
		ReviewAttribution: protocol.ReviewAttribution{Reviewer: "release-review", PolicyVersion: "assisted-v1", ReviewedAt: "2026-10-02T10:00:00Z"},
	}
	file := saveLearningRequest(c.db+"-review.json", r)
	args := []string{"learning", "review", "--project", "A", "--database-id", status(c).DatabaseID, "--request", file}
	expectError(c.run(args...), "REVIEW_REQUIRED")
	draft := readFixtureAdvice(c, "linux")
	require(len(draft.Items) == 0, "a draft reached the selection: %+v", draft)
	policy := filepath.Join(c.db, "review-policy.json")
	const grant = `{"policy_version":"assisted-v1","grants":[{"scope":"project:A","reviewer":"release-review","reviewer_origin":"authorized_agent","knowledge_kinds":["lesson","warning"]}]}`
	check(os.WriteFile(policy, []byte(grant), 0600))
	family := verifyQualificationCrash(c, faultBinary, candidate, args)
	shutdown(c)
	read := []string{"knowledge", "read", "--project", "A", "--id", family}
	knowledge := decode[protocol.KnowledgeReadResult](c.run(read...))
	require(knowledge.Revision.KnowledgeID == family && knowledge.Revision.Revision == 1 && knowledge.Revision.Lifecycle == "qualified" &&
		knowledge.SupportStatus == "current" && knowledge.Revision.Review == r.ReviewAttribution, "lost revision or review on reopen: %+v", knowledge)
	var review protocol.QualificationReview
	check(json.Unmarshal(knowledge.Review, &review))
	require(review.ProposalID == candidate && review.ReviewerOrigin == "authorized_agent" && review.AllowedScope == r.Scope, "lost policy grant: %+v", review)
	exact := decode[protocol.KnowledgeReadResult](c.run(append(read, "--revision", "1")...))
	require(bytes.Equal(exact.Review, knowledge.Review), "explicit revision returned a different review")
	expectError(c.run("knowledge", "read", "--project", "B", "--include-global", "--id", family), "NOT_FOUND")
	verifyAdviceSelection(c, family, candidate)
	verifyApplications(c, faultBinary, family)
	check(os.WriteFile(policy, []byte(`{"policy_version":"revoked","grants":[]}`), 0600))
	replay := write(c, args...)
	require(replay.ID == family && replay.Replayed, "revoking a grant lost its prior committed receipt")
	rejected := r
	rejected.Key = "review-after-revocation"
	rejectedArgs := append([]string{}, args...)
	rejectedArgs[len(rejectedArgs)-1] = saveLearningRequest(c.db+"-revoked-review.json", rejected)
	expectError(c.run(rejectedArgs...), "REVIEW_REQUIRED")
	publicHistory := seedIndependentPublication(c, source)
	write(c, "invalidate", "--project", "A", "--key", "retract-package-proof", "--id", source, "--reason", "Runner report withdrawn", "--source", "Release reviewer")
	stale := decode[protocol.KnowledgeReadResult](c.run(read...))
	require(stale.SupportStatus == "stale" && stale.Revision.Revision == 1, "lost material support was still current")
	assertNoDirectAdvice(readFixtureAdvice(c, "linux"), "EVIDENCE_STALE")
	verifyLearningDeletion(c, faultBinary, family, candidate, source, args, publicHistory)
}

package main

import (
	"path/filepath"
	"strings"

	lbug "github.com/LadybugDB/go-ladybug"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func verifyAdviceRevisionHistory(c cli) {
	c.env = append(c.env, "BIGBRAIN_VECTOR_INDEX=off")
	source := write(c, recordArgs("release-check", "The relocated package loaded its resource.", "Installed package check", "--project", "A")...).ID
	shutdown(c)

	const family = "package-resource-check"
	const old = "Check the package resource before relocation."
	const current = "Check the package resource after relocation."
	seedAdviceRevisionHistory(c, source, family, old, current)
	defer shutdown(c)

	history := decode[protocol.KnowledgeReadResult](c.run("knowledge", "read", "--project", "A", "--id", family, "--revision", "1"))
	require(history.Revision.Revision == 1 && history.Revision.Lifecycle == "superseded" &&
		history.Revision.Statement == old && history.SupportStatus == "current" && history.Review != nil,
		"historical fixture lost its reviewed supported revision: %+v", history)

	packet := readFixtureAdvice(c, "linux")
	require(len(packet.Items) == 1, "expected only the current revision in advice: %+v", packet)
	item := packet.Items[0]
	require(item.KnowledgeID == family && item.Revision == 2 && item.Disposition == "recommended" &&
		item.Statement == current && strings.Contains(packet.Content, current) && !strings.Contains(packet.Content, old),
		"advice failed to select the current revision: %+v", packet)
}

// First qualification can only create rev 1. Seed an existing multi-revision
// database with the daemon stopped, then exercise its ordinary CLI read path.
func seedAdviceRevisionHistory(c cli, source, family, old, current string) {
	config := lbug.DefaultSystemConfig()
	config.MaxNumThreads = 2
	db, err := lbug.OpenDatabase(filepath.Join(c.db, "memory.lbug"), config)
	check(err)
	defer db.Close()
	conn, err := lbug.OpenConnection(db)
	check(err)
	defer conn.Close()

	const scope = "project:A"
	approval := protocol.ReviewAttribution{Reviewer: "fixture-reviewer", PolicyVersion: "release-policy", ReviewedAt: "2026-10-02T10:00:00Z"}
	insert, err := conn.Prepare(`MATCH (m:Memory {scope:$scope,id:$source})
CREATE (v:LearningRevision {id:$id,knowledge_id:$family,scope:$scope,revision:$ordinal,lifecycle:$lifecycle,
  required_support:1,payload:$revision,search_terms:['package','resource']}),
  (v)-[:LearningSupport {scope:$scope}]->(m),
  (:LearningReview {id:$id,scope:$scope,decision:'accept',payload:$review})`)
	check(err)
	defer insert.Close()
	for i, row := range []struct{ id, state, statement string }{
		{family, "superseded", old},
		{family + "-2", "qualified", current},
	} {
		ordinal := int64(i + 1)
		revision, err := protocol.CanonicalLearningJSON(protocol.KnowledgeRevision{
			ContractVersion: 1, Kind: "knowledge_revision", KnowledgeID: family, Revision: ordinal, Scope: scope,
			KnowledgeKind: "warning", Lifecycle: "qualified", Statement: row.statement,
			AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{},
			VerificationRecipe: []string{"Launch the installed package."}, ApprovedSource: "Installed package check", Review: approval,
		})
		check(err)
		review, err := protocol.CanonicalLearningJSON(protocol.QualificationReview{
			ID: row.id, Scope: scope, Decision: "accept", Rationale: "The release check exercised the package.",
			ReviewerOrigin: "authorized_agent", AllowedScope: scope, AllowedKinds: []string{"warning"}, ReviewAttribution: approval,
		})
		check(err)
		result, err := conn.Execute(insert, map[string]any{
			"scope": scope, "source": source, "id": row.id, "family": family, "ordinal": ordinal,
			"lifecycle": row.state, "revision": string(revision), "review": string(review),
		})
		check(err)
		result.Close()
	}
	rows(conn, `MATCH (v:LearningRevision {revision:2}) CREATE (:LearningHead {knowledge_id:v.knowledge_id,scope:v.scope,revision:v.revision})`)
}

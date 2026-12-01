package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Seed through the shipped daemon routes. Keep the graph files and native
// receipts identical to those produced by ordinary clients.
func seedAdviceResources(c cli, startArg, endArg, headsArg string) {
	start, err := strconv.Atoi(startArg)
	check(err)
	end, err := strconv.Atoi(endArg)
	check(err)
	heads, err := strconv.Atoi(headsArg)
	check(err)
	require(start >= 0 && end > start && end <= 10000 && heads >= 1 && heads <= 160, "invalid seed range")
	data := filepath.Join(c.dir, "seed.json")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	client, err := daemon.Connect(ctx, c.db, false)
	check(err)
	require(client != nil, "start the benchmark daemon before seeding")
	defer shutdown(c)
	call := func(op string, request, result any) {
		check(client.Call(ctx, op, request, result))
	}
	write := func(op string, request any) string {
		var receipt protocol.WriteResult
		call(op, request, &receipt)
		require(receipt.ID != "" && !receipt.Replayed, "unexpected seed receipt: %+v", receipt)
		return receipt.ID
	}
	const scope = "project:A"
	for i := start; i < end; i++ {
		k := fmt.Sprintf("corpus-%05d", i)
		project := scope
		switch i % 10 {
		case 7, 8:
			project = "project:B"
		case 9:
			project = "global"
		}
		body := fmt.Sprintf("Module %02d records a workspace configuration observation in %s. Cache metadata and permissões.", i%53, k)
		write("record", protocol.RecordRequest{Scope: project, Key: k, Text: body, Source: k + ".md"})
	}
	var seed struct {
		Evidence string `json:"evidence"`
		Episode  string `json:"episode"`
		Family   string `json:"family"`
		Heads    int    `json:"qualified_heads"`
	}
	if start == 0 {
		grants := []byte(`{"policy_version":"release-policy","grants":[{"scope":"project:A","reviewer":"release-review","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]}]}`)
		check(os.WriteFile(filepath.Join(c.db, "review-policy.json"), grants, 0600))
		proof := checkPackagedResource(c, "resource-profile", revisionTime, false)
		seed.Evidence = write("evidence-record-v1", proof)
		trial := revisionTrial{cli: c, pin: client.Status().DatabaseID}
		seed.Episode = trial.episode("resource-profile", "Relocate a package while retaining its external resource.", "external", []string{seed.Evidence})
	} else {
		readFixture(data, &seed)
	}
	require(heads >= seed.Heads, "cannot remove seeded heads")
	submit := func(i int, statement, mode string) (string, string) {
		key := fmt.Sprintf("resource-%03d", i)
		evidence, episode := seed.Evidence, seed.Episode
		if i != 0 {
			evidence = write("evidence-record-v1", protocol.EvidenceRecordRequest{
				Scope: scope, Key: key + "-evidence", Text: "The fixture models a distinct deployment constraint.",
				Source: key + ".fixture", Origin: "user_statement", EvidenceGroupID: key, ObservedAt: revisionTime,
			})
			episode = write("experience-start-v1", protocol.ExperienceStartRequest{
				Scope: scope, Key: key + "-episode", TaskID: key, Goal: "Verify the fixture's release resource constraint.",
				Context: protocol.TaskContext{}, ContextOrigins: map[string]protocol.ContextOrigin{}, StartedAt: revisionTime,
				Producer: protocol.Producer{Agent: "fixture", PromptVersion: "1", Source: "BB-0095"}, EvidenceIDs: []string{evidence},
			})
		}
		var bundle protocol.LearningPrepareResult
		call("learning-prepare-v1", protocol.LearningPrepareRequest{Scope: scope, ExperienceID: episode}, &bundle)
		require(!bundle.Truncated && bundle.SourceSnapshot != "", "incomplete seed evidence")
		condition := protocol.Condition{All: []protocol.Condition{
			{Field: "target.os", Op: "eq", Value: "linux"}, {Field: "deployment.mode", Op: "eq", Value: mode},
		}}
		id := write("learning-submit-v1", protocol.LearningSubmitRequest{Key: key, ExperienceID: episode, KnowledgeProposal: protocol.KnowledgeProposal{
			Scope: scope, KnowledgeKind: "warning", Statement: statement, AppliesWhen: condition, ExcludedWhen: []protocol.Condition{},
			VerificationRecipe:    []string{"Lance o pacote realocado e confira a saída. 検証 🧪"},
			SupportingEvidenceIDs: []string{evidence}, ContraryEvidenceIDs: []string{},
			Rationale:   "The resource access check verified the missing file after relocation.",
			Limitations: []string{"Synthetic performance corpus."},
			Producer:    protocol.Producer{Agent: "fixture", PromptVersion: "1", Source: "BB-0095"}, SourceSnapshot: bundle.SourceSnapshot,
		}})
		return id, bundle.SourceSnapshot
	}
	for i := seed.Heads; i < heads; i++ {
		statement, mode := fmt.Sprintf("Relocated package resource variant %03d records an unrelated deployment constraint.", i), "fixture-"+strconv.Itoa(i)
		if i == 0 {
			statement, mode = "Bundle the external resource in the relocated package and verify its installed output.", "external"
		}
		proposal, snapshot := submit(i, statement, mode)
		key := fmt.Sprintf("qualify-%03d", i)
		qualified := write("knowledge-qualify-v1", protocol.KnowledgeQualifyRequest{
			Scope: scope, Key: key, ProposalID: proposal, SourceSnapshot: snapshot, Decision: "accept",
			Rationale:         "The scoped source provides an explicit release resource check.",
			ReviewAttribution: protocol.ReviewAttribution{Reviewer: "release-review", PolicyVersion: "release-policy", ReviewedAt: revisionTime},
		})
		if i == 0 {
			seed.Family = qualified
			submit(999, "Relocated package external resource could be ignored pending review.", "external")
		}
	}
	seed.Heads = heads
	blob, err := json.Marshal(seed)
	check(err)
	check(os.WriteFile(data, blob, 0600))
	fmt.Println(string(blob))
}

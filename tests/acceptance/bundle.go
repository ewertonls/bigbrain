package main

import (
	"bytes"
	"encoding/json"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func verifyBundlePreparation(c cli, faultBinary, episode, source, foreign string) {
	args := []string{"learning", "prepare", "--experience", episode, "--project", "A"}
	first := c.run(args...)
	bundle := decode[protocol.LearningPrepareResult](first)
	require(!bundle.Truncated && bundle.ExperienceID == episode && bundle.Base == nil && len(bundle.SourceSnapshot) == 64, "invalid source snapshot: %+v", bundle)
	require(!bytes.Contains(first.envelope.Result, []byte(foreign)), "foreign ID in prepared snapshot")
	kinds := map[string]int{}
	for _, record := range bundle.Records {
		var item struct{ Kind, Scope string }
		check(json.Unmarshal(record, &item))
		require(item.Scope == "project:A", "material record in incorrect scope: %s", record)
		kinds[item.Kind]++
	}
	require(kinds["attempt"] == 2 && kinds["outcome"] == 3 && kinds["evidence"] >= 2, "bundle lost effective executions or original evidence: %v", kinds)
	write(c, recordArgs("other-private", "private string outside requested project", "foreign metadata", "--project", "B")...)
	shutdown(c)
	second := c.run(args...)
	decode[protocol.LearningPrepareResult](second)
	require(bytes.Equal(first.envelope.Result, second.envelope.Result), "foreign write or restart changed the bundle")
	expectError(c.run("learning", "prepare", "--experience", episode, "--project", "B"), "NOT_FOUND")
	expectError(c.run(append(args, "--knowledge", "absent", "--expected-revision", "1")...), "NOT_FOUND")
	write(c, "invalidate", "--project", "A", "--key", "withdraw-run", "--id", source, "--reason", "Bad fixture configuration", "--source", "Test reviewer")
	withdrawn := decode[protocol.LearningPrepareResult](c.run(args...))
	require(withdrawn.SourceSnapshot != bundle.SourceSnapshot, "source invalidation did not change material snapshot")
	verifyCandidateSubmission(c, faultBinary, withdrawn)
}

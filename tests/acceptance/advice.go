package main

import (
	"bytes"
	"os/exec"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func readFixtureAdvice(c cli, targetOS string) protocol.TaskAdviceResult {
	r := protocol.TaskAdviceRequest{
		Scope: "project:A", TaskID: "target-resource", Goal: "Check for the package resource after relocation",
		Context: protocol.TaskContext{}, ContextOrigins: map[string]protocol.ContextOrigin{},
		MaxContentBytes: 8192, MaxItems: 5,
	}
	if targetOS != "" {
		r.Context["target.os"] = targetOS
		r.ContextOrigins["target.os"] = protocol.ContextOrigin{Origin: "user_statement", Source: "Release target"}
	}
	path := saveLearningRequest(c.db+"-advice.json", r)
	return decode[protocol.TaskAdviceResult](c.run("advise", "--project", "A", "--task", path))
}

func assertNoDirectAdvice(result protocol.TaskAdviceResult, reason string) {
	found := slices.Contains(result.Reasons, reason)
	for _, item := range result.Items {
		require(item.Disposition != "recommended", "unexpected direct advice: %+v", item)
		found = found || slices.Contains(item.Reasons, reason)
	}
	require(found, "missing %s: %+v", reason, result)
}

func verifyAdviceSelection(c cli, family, candidate string) {
	args := []string{"query", "--project", "A", "--mode", "text", "--text", "package resource"}
	before := c.run(args...)
	check(before.err)
	matched := readFixtureAdvice(c, "linux")
	require(len(matched.Items) == 1 && matched.Items[0].KnowledgeID == family && matched.Items[0].Revision == 1 &&
		matched.Items[0].Disposition == "recommended" && len(matched.ContextFingerprint) == 64, "eligible revision missing: %+v", matched)
	path := c.db + "-advice.json"
	result, err := exec.Command(c.bin, "--db", c.db, "advise", "--project", "A", "--task", path).Output()
	check(err)
	require(string(result) == matched.Content && len(result) == matched.ContentBytes, "plain CLI differs from JSON content")
	expectError(c.run("advise", "--project", "B", "--task", path), "INVALID_SCOPE")
	missing := readFixtureAdvice(c, "")
	assertNoDirectAdvice(missing, "CONTEXT_MISSING")
	require(len(missing.Items) == 1 && slices.Contains(missing.Items[0].MissingFields, "target.os"), "missing prerequisite was lost: %+v", missing)
	wrong := readFixtureAdvice(c, "macos")
	for _, item := range wrong.Items {
		require(item.Disposition != "recommended", "incompatible target received a recommendation")
	}
	require(wrong.ContextFingerprint != matched.ContextFingerprint, "changing target facts did not change the read descriptor")
	after := c.run(args...)
	check(after.err)
	require(bytes.Equal(before.envelope.Result, after.envelope.Result), "advice changed ordinary raw retrieval")
	write(c, recordArgs("b-advice", "package resource after relocation", "foreign-release", "--project", "B")...)
	shutdown(c)
	repeat := readFixtureAdvice(c, "linux")
	require(repeat.ContextFingerprint == matched.ContextFingerprint && repeat.Content == matched.Content, "restart or a private write changed the selection")
	counter := write(c, recordArgs("counter-advice", "The check can miss a resource loaded at runtime", "Runtime log", "--project", "A")...).ID
	dispute := write(c, "reconcile", "--project", "A", "--key", "advice-dispute", "--supporting", candidate, "--contrary", counter,
		"--outcome", "disputed", "--text", "Loading only a static resource misses runtime behavior", "--applies-when", "Packaging the release",
		"--rationale", "The runtime exposes a different result", "--author", "release-review", "--source", "Target fixture").ID
	conflict := readFixtureAdvice(c, "linux")
	assertNoDirectAdvice(conflict, "CONFLICT_UNRESOLVED")
	write(c, "invalidate", "--project", "A", "--key", "withdraw-dispute", "--id", dispute, "--reason", "Runtime test targeted another build", "--source", "Release reviewer")
}

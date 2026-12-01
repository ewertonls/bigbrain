package main

import (
	"bytes"
	"encoding/json"

	lbug "github.com/LadybugDB/go-ladybug"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func killAtCommit(c cli, faults, phase string, args []string) {
	shutdown(c)
	owner, _, waiting := pausedWrite(c, faults, phase, args)
	interrupt(owner, waiting)
}

func verifyQualificationCrash(c cli, faults, candidate string, args []string) string {
	history := func() *protocol.CandidateHistory {
		return decode[protocol.HistoryResult](c.run("history", "--project", "A", "--id", candidate)).Candidate
	}
	inspect := func(want int64) {
		shutdown(c)
		counts := readSnapshot(c, func(conn *lbug.Connection) []int64 {
			var counts []int64
			for _, pattern := range []string{"(:LearningReview)", "(:LearningHead)", "(:LearningRevision)", "(:LearningRevision)-[:LearningSupport]->(:Memory)", "(:Receipt {key:'qualify'})"} {
				counts = append(counts, rows(conn, "MATCH "+pattern+" RETURN count(*);")[0][0].(int64))
			}
			return counts
		})
		for _, count := range counts {
			require(count == want, "partial qualification graph or receipt: %v", counts)
		}
	}
	killAtCommit(c, faults, "before", args)
	h := history()
	inspect(0)
	require(h != nil && h.Lifecycle == "candidate" && len(h.Reviews) == 0 && len(readFixtureAdvice(c, "linux").Items) == 0,
		"interrupted qualification leaked partial records")
	killAtCommit(c, faults, "after", args)
	h = history()
	inspect(1)
	require(h != nil && h.Lifecycle == "qualified" && len(h.Reviews) == 1, "committed review was absent or duplicated")
	got := write(c, args...)
	require(got.Replayed && got.ID == h.Reviews[0].ID, "lost response changed the qualified family")
	return got.ID
}

// Preserve a public copy and a measured project B relationship to it.
func seedIndependentPublication(c cli, source string) func() {
	proposal := write(c, "consolidate", "--project", "A", "--key", "recovery-draft", "--evidence", source).ID
	public := write(c, "publish", "--project", "A", "--key", "recovery-public", "--proposal", proposal,
		"--text", "Check installed resources", "--source", "Public release review", "--approve").ID
	local := write(c, recordArgs("recovery-target", "Checked installed assets", "Target report", "--project", "B")...).ID
	link := write(c, "link", "--project", "B", "--key", "recovery-link", "--from", local, "--to", public, "--type", "applies", "--source", "Target report").ID
	write(c, "feedback", "--project", "B", "--include-global", "--key", "recovery-feedback", "--relationship", link, "--author", "target reviewer", "--source", "Target check")
	read := func() json.RawMessage {
		return decode[json.RawMessage](c.run("history", "--project", "B", "--include-global", "--id", public))
	}
	before := read()
	var h protocol.HistoryResult
	check(json.Unmarshal(before, &h))
	require(h.Memory.ID == public && len(h.Related) == 1 && h.Related[0].Path.ActivationCount != nil && *h.Related[0].Path.ActivationCount == 1, "missing independent public copy or project B count")
	return func() {
		require(bytes.Equal(before, read()), "private deletion changed public content or B statistics")
	}
}

func verifyLearningDeletion(c cli, faults, family, candidate, source string, acceptance []string, checkPublic func()) {
	cite := []string{"evidence", "record", "--project", "A", "--request", c.db + "-pass-check.json"}
	require(write(c, cite...).ID == source, "fixture does not own the saved evidence request")
	write(c, "delete", "--project", "A", "--key", "erase-proof", "--id", source)
	expectError(c.run(cite...), "RESOURCE_DELETED")
	expectError(c.run("history", "--project", "A", "--id", source), "NOT_FOUND")
	assertNoDirectAdvice(readFixtureAdvice(c, "linux"), "EVIDENCE_STALE")
	checkPublic()
	erase := protocol.MemoryWriteRequest{Scope: "project:A", Key: "erase-family", ID: family}
	args := []string{"knowledge", "delete", "--project", "A", "--request", saveLearningRequest(c.db+"-erase.json", erase)}
	read := []string{"knowledge", "read", "--project", "A", "--id", family}
	killAtCommit(c, faults, "before", args)
	original := decode[protocol.KnowledgeReadResult](c.run(read...))
	require(original.Revision.KnowledgeID == family && original.SupportStatus == "stale" && write(c, acceptance...).Replayed, "uncommitted delete changed the revision or its receipt")
	killAtCommit(c, faults, "after", args)
	expectError(c.run(read...), "NOT_FOUND")
	expectError(c.run(acceptance...), "RESOURCE_DELETED")
	replay := write(c, args...)
	require(replay.Replayed && replay.ID == family, "lost deletion acknowledgment")
	require(len(readFixtureAdvice(c, "linux").Items) == 0, "deleted family still selected")
	h := decode[protocol.HistoryResult](c.run("history", "--project", "A", "--id", candidate))
	require(h.Candidate != nil && h.Candidate.ExperienceID != nil && len(h.Candidate.Reviews) == 0 && len(h.Candidate.SupportingEvidenceIDs) == 0, "erased approval or citation remained in candidate history")
	uses := decode[protocol.ApplicationReadResult](c.run("application", "read", "--project", "A", "--id", "decision-package"))
	require(len(uses.Events) == 2 && uses.Events[1].KnowledgeID == family && uses.Events[1].KnowledgeRevision == 1 && uses.Events[1].Current, "erasure changed original application attribution")
	for _, read := range [][]string{
		{"learning", "prepare", "--project", "A", "--experience", *h.Candidate.ExperienceID},
		{"experience", "read", "--project", "A", "--id", *h.Candidate.ExperienceID},
		{"experience", "read", "--project", "A", "--id", uses.Events[1].ExperienceID},
		{"history", "--project", "A", "--id", candidate},
	} {
		packet := decode[json.RawMessage](c.run(read...))
		require(!bytes.Contains(packet, []byte(source)) && !bytes.Contains(packet, []byte(c.db+"-check-second.log")), "deleted citation or private check path in %s", read[:2])
	}
	checkPublic()
}

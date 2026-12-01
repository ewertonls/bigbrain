package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
	"golang.org/x/sys/unix"
)

func verifyReviewedHandoff(c cli) {
	defer shutdown(c)
	check(os.Mkdir(c.dir, 0700))
	c.env = []string{"BIGBRAIN_CODEX_STATE=" + c.db + "-state", "CODEX_THREAD_ID=session-A"}
	decode[json.RawMessage](c.run("project", "init", "A"))
	const draft = `{"producer":"acceptance","memory":{"type":"decision","text":"Use a socket.","source":"fixture/transport"},"evidence":{"type":"observation","text":"Only one daemon owns the database.","source":"fixture/daemon"}}`
	type staged struct {
		ID       string
		Status   string
		Manifest struct {
			IDs    []string
			LinkID string `json:"link_id"`
		}
	}
	stage := func(input string) staged {
		return decode[staged](c.invokeInput(strings.NewReader(input), "--json", "handoff", "stage"))
	}
	discard := stage(strings.Replace(draft, "Use a socket.", "Abandoned proposal.", 1))
	decode[staged](c.run("handoff", "dismiss", "--id", discard.ID, "--revision", "1"))
	require(len(decode[matches](c.run("query", "--mode", "text", "--text", "socket")).Items) == 0, "unreviewed draft became searchable")
	d := stage(draft)
	// The first record committed, but its acknowledgement did not reach the
	// local manifest. Replay must recover its ID before submitting the link.
	first := decode[writeResult](c.run("record", "--key", d.ID+"/decision", "--type", "decision", "--text", "Use a socket.", "--source", "fixture/transport"))
	save := func() staged { return decode[staged](c.run("handoff", "save", "--id", d.ID, "--revision", "1")) }
	saved := save()
	require(saved.Status == "saved" && len(saved.Manifest.IDs) == 2 && saved.Manifest.IDs[0] == first.ID && saved.Manifest.LinkID != "", "incomplete reviewed handoff")
	require(save().Manifest.LinkID == saved.Manifest.LinkID, "replay created another relationship")
	require(queryText(c, "Abandoned", "text", "5").Count == 0, "dismissed proposal became searchable")
	type packet struct {
		Text    string
		Receipt struct{ Bytes int }
	}
	recovered := decode[packet](c.run("context", "--session", "session-B", "--preview"))
	require(strings.Contains(recovered.Text, "fixture/transport") && strings.Contains(recovered.Text, first.ID) && len(recovered.Text) == recovered.Receipt.Bytes && recovered.Receipt.Bytes <= 8192, "cross-session context missing or oversized")

	// Interrupt the next reviewed save after record and link acknowledgements.
	// The blocked pointer belongs only to this disposable fixture.
	latest, err := filepath.Glob(filepath.Join(c.db+"-state", "latest-*.json"))
	check(err)
	require(len(latest) == 1, "expected one reviewed handoff pointer")
	backup := latest[0] + ".backup"
	check(os.Rename(latest[0], backup))
	check(os.Mkdir(latest[0], 0700))
	pending := stage(draft)
	for range 2 {
		result := c.run("handoff", "save", "--id", pending.ID, "--revision", "1")
		check(result.err)
		require(result.envelope.Error != nil, "pointer failure unexpectedly reported a completed save")
	}
	check(os.Remove(latest[0]))
	check(os.Rename(backup, latest[0]))
	hook := func(session, event, source string) string {
		data, err := json.Marshal(map[string]string{"cwd": c.dir, "session_id": session, "hook_event_name": event, "source": source})
		check(err)
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, c.bin, "--db", c.db, "plugin", "hook")
		cmd.Dir, cmd.Env, cmd.Stdin = c.dir, append(os.Environ(), c.env...), bytes.NewReader(data)
		out, err := cmd.Output()
		check(err)
		return string(out)
	}
	hook("session-A", "Stop", "")
	require(strings.Contains(hook("session-A", "SessionStart", "startup"), "fixture/transport"), "hook failed to emit reviewed handoff")
	require(!strings.Contains(hook("session-A", "SessionStart", "startup"), "fixture/transport"), "duplicate startup emitted again")
	decode[packet](c.run("context", "--session", "session-B", "--id", first.ID))
	decode[packet](c.run("context", "--session", "session-B", "--id", first.ID))
	files, err := filepath.Glob(filepath.Join(c.db+"-state", "activity-*.json"))
	check(err)
	require(len(files) == 1, "expected one project history")
	data, err := os.ReadFile(files[0])
	check(err)
	var events []struct {
		Kind     string
		Revision int
	}
	check(json.Unmarshal(data, &events))
	counts := map[string]int{}
	for _, e := range events {
		counts[e.Kind]++
		if e.Kind == "handoff_dismissed" {
			require(e.Revision == 1, "incorrect dismissed revision")
		}
	}
	require(len(events) == 7 && counts["context_emitted"] == 3 && counts["handoff_partial"] == 1 && counts["handoff_saved"] == 2 && counts["handoff_dismissed"] == 1, "unexpected activity after retries: %v", counts)
	for _, private := range []string{"fixture/transport", "Use a socket.", "Abandoned proposal.", "Only one daemon"} {
		require(!bytes.Contains(data, []byte(private)), "activity retained private content")
	}

	// Freeze the last real emission. Repeated advice reads must leave both the
	// session receipt and the project activity sequence byte-identical.
	recalls, err := filepath.Glob(filepath.Join(c.db+"-state", "recall-*.json"))
	check(err)
	require(len(recalls) > 0, "missing recall state before advice")
	state := map[string][]byte{}
	for _, path := range append(recalls, files[0]) {
		state[path], err = os.ReadFile(path)
		check(err)
	}
	briefing := protocol.TaskAdviceRequest{Scope: "project:A", TaskID: "review", Goal: "Inspect transport", Context: protocol.TaskContext{}, ContextOrigins: map[string]protocol.ContextOrigin{}, MaxContentBytes: 8192, MaxItems: 5}
	taskFile := saveLearningRequest(c.db+"-briefing.json", briefing)
	for range 2 {
		decode[protocol.TaskAdviceResult](c.run("advise", "--project", "A", "--task", taskFile))
	}
	for _, name := range []string{"UserPromptSubmit", "TaskComplete", "Stop"} {
		require(strings.TrimSpace(hook("session-A", name, "")) == "{}", "missing intent or verifier context was inferred from %s", name)
	}
	for path, before := range state {
		after, err := os.ReadFile(path)
		check(err)
		require(bytes.Equal(before, after), "advice changed prior emission state")
	}
	// Delay startup on either side of its delivery decision in a new session.
	path := files[0]
	startup := func() string { return hook("deadline-session", "SessionStart", "startup") }
	lock, err := os.OpenFile(path+".lock", os.O_RDWR, 0600)
	check(err)
	check(unix.Flock(int(lock.Fd()), unix.LOCK_EX))
	require(strings.TrimSpace(startup()) == "{}", "hook emitted after timing out waiting for the project lock")
	check(lock.Close())
	after, err := os.ReadFile(path)
	check(err)
	require(bytes.Equal(after, data), "undelivered startup changed activity")

	// The receipt is committed but a FIFO blocks publication until the CLI exits.
	check(os.Rename(path, path+".backup"))
	check(unix.Mkfifo(path, 0600))
	require(strings.Contains(startup(), "fixture/transport"), "slow publication lost the accepted hook response")
	check(os.Remove(path))
	check(os.Rename(path+".backup", path))
	require(!strings.Contains(startup(), "fixture/transport"), "delivered startup was repeated")
	after, err = os.ReadFile(path)
	check(err)
	require(bytes.Count(after, []byte(`"session_id":"deadline-session"`)) == 1, "expected one recovered startup")
}

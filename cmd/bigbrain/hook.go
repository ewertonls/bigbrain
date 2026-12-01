package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/ewertonls/bigbrain/internal/daemon"
)

type sessionPolicy struct {
	Paused           bool   `json:"paused"`
	DisableStartup   bool   `json:"disable_startup"`
	DisableCompact   bool   `json:"disable_compact"`
	ProjectOnly      bool   `json:"project_only"`
	DisableBootstrap bool   `json:"disable_bootstrap"`
	TaskIntent       bool   `json:"task_intent"`
	PrepareResult    bool   `json:"prepare_result"`
	TriggerDatabase  string `json:"trigger_database_id,omitempty"`
}

type hookEvent struct {
	Session  string `json:"session_id"`
	Agent    string `json:"agent_id"`
	Cwd      string `json:"cwd"`
	Event    string `json:"hook_event_name"`
	Source   string `json:"source"`
	Prompt   string `json:"prompt"`
	TurnID   string `json:"turn_id"`
	PromptID string `json:"prompt_id"`
}

var errSkip = errors.New("hook skipped")

const checkpointInstruction = `BigBrain checkpoint
Before finishing a substantive task, consider whether it produced a durable decision, a verified finding, or a reusable lesson.
If so, include a brief suggestion in your final reply with the exact memory text, its source, and the destination (the current project by default).
Skip routine work and suggestions already shown.
Wait for the user's explicit approval of the proposal before staging or saving it.
After approval, use the BigBrain checkpoint workflow to save the approved text and source.`

type hookDelivery struct {
	text    string
	written chan error
}

func writeHookResponse(out io.Writer, event, text string) error {
	response := map[string]any{}
	if text != "" {
		response["hookSpecificOutput"] = map[string]string{"hookEventName": event, "additionalContext": text}
	}
	return json.NewEncoder(out).Encode(response)
}

func runPluginHook(db string, in io.Reader, out io.Writer) error {
	start := time.Now()
	// Leave the launcher time to start the process and return its buffered JSON
	// within the two-second adapter budget.
	ctx, cancel := context.WithDeadline(context.Background(), start.Add(1850*time.Millisecond))
	defer cancel()
	// Reserve the end of the host budget for the local receipt or failed save.
	work, stop := context.WithDeadline(ctx, start.Add(1750*time.Millisecond))
	defer stop()
	offers := make(chan hookDelivery)
	deliver := func(text string) error {
		d := hookDelivery{text: text, written: make(chan error, 1)}
		select {
		case offers <- d:
			return <-d.written
		case <-work.Done():
			return work.Err()
		}
	}
	// A slow or malformed host input must not hold up the session. This command
	// handles one event and exits, releasing a blocked stdin reader.
	type response struct{ event, text string }
	result := make(chan response, 1)
	go func() {
		var e hookEvent
		data, err := io.ReadAll(io.LimitReader(in, 65537))
		if err != nil || len(data) > 65536 || json.Unmarshal(data, &e) != nil {
			result <- response{}
			return
		}
		result <- response{e.Event, handlePluginHook(work, start, db, e, deliver)}
	}()
	select {
	case r := <-result:
		if work.Err() != nil {
			r.text = ""
		}
		return writeHookResponse(out, r.event, r.text)
	case <-ctx.Done():
		return writeHookResponse(out, "", "")
	case d := <-offers:
		if err := work.Err(); err != nil {
			d.written <- err
			return writeHookResponse(out, "", "")
		}
		// Only a successful host write authorizes the worker to install its
		// prepared receipt. Slow filesystem operations stay off the output path.
		err := writeHookResponse(out, "SessionStart", d.text)
		d.written <- err
		if err != nil {
			return err
		}
		// Publication may finish on the next project write if time runs out.
		select {
		case <-result:
		case <-ctx.Done():
		}
		return nil
	}
}

func handlePluginHook(ctx context.Context, start time.Time, db string, e hookEvent, deliver func(string) error) string {
	flush := e.Event == "Stop" || e.Event == "PreCompact"
	startup := e.Event == "SessionStart" && (e.Source == "startup" || e.Source == "resume" || e.Source == "compact")
	prompt := e.Event == "UserPromptSubmit" && e.promptIdentity() != ""
	if (!flush && !startup && !prompt) || e.Session == "" || !filepath.IsAbs(e.Cwd) {
		return ""
	}
	p := pluginOptions{cwd: e.Cwd, session: e.Session, agent: e.Agent, include: true, state: os.Getenv("BIGBRAIN_CODEX_STATE")}
	b, err := p.bind(ctx, db)
	if err != nil {
		return ""
	}
	dir, err := p.stateDir()
	if err != nil {
		return ""
	}
	eventName := e.Event
	if eventName == "SessionStart" {
		eventName += "/" + e.Source
	}
	if err = updateState(ctx, b.sessionFile(dir, "hooks"), func(h *observedHooks) error {
		if *h == nil {
			*h = observedHooks{}
		}
		(*h)[eventName] = start.UTC()
		return nil
	}); err != nil {
		return ""
	}
	policy, err := readState[sessionPolicy](b.sessionFile(dir, "policy"))
	if err != nil || policy.Paused {
		return ""
	}
	if prompt {
		return taskPromptContext(ctx, b, dir, policy, e)
	}
	if flush {
		databaseID, err := daemon.ExistingDatabaseID(b.Database)
		if err != nil {
			return ""
		}
		next, err := nextHandoffRetry(ctx, b, dir, databaseID)
		if err == nil {
			_, _ = saveHandoff(ctx, b, dir, next.ID, next.Revision, false)
		}
		return ""
	}
	if (e.Source == "compact" && policy.DisableCompact) || (e.Source != "compact" && policy.DisableStartup) {
		return ""
	}
	b.IncludeGlobal = !policy.ProjectOnly
	hookRecall(ctx, start, b, dir, e.Source, !policy.DisableBootstrap, deliver)
	return checkpointInstruction
}

// A retry that keeps failing must not consume every subsequent Stop. Advance
// one cursor before making the RPC, even when the process later times out.
func nextHandoffRetry(ctx context.Context, b binding, dir, databaseID string) (handoffDraft, error) {
	var next handoffDraft
	cursor := b.sessionFile(dir, "handoff-retry-"+stateKey(databaseID))
	err := updateState(ctx, cursor, func(last *string) error {
		afterLast := *last == ""
		err := visitPendingSaves(ctx, b.sessionFile(dir, "drafts"), b, func(d handoffDraft) bool {
			if d.Manifest.DatabaseID != databaseID {
				return true
			}
			if next.Manifest == nil || afterLast {
				next = d
			}
			if afterLast {
				return false
			}
			afterLast = d.ID == *last
			return true
		})
		if err != nil {
			return err
		}
		if next.Manifest == nil {
			return errSkip
		}
		*last = next.ID
		return nil
	})
	return next, err
}

func hookRecall(ctx context.Context, start time.Time, b binding, dir, source string, bootstrap bool, deliver func(string) error) {
	path := b.sessionFile(dir, "recall")
	old, err := readState[recallState](path)
	if err != nil {
		return
	}
	input := recallInput{Bootstrap: bootstrap, IDs: old.seeds()}
	matches, fallback, err := recallMatches(ctx, b, dir, input, false)
	if err != nil {
		return
	}
	var packet contextPacket
	_ = commitActivity(ctx, b, path, func(s *recallState) (*activityEvent, error) {
		// Coalesce concurrent deliveries; the host does not supply an event ID.
		if s.EpochStart.After(start) {
			return nil, errSkip
		}
		const prefix = checkpointInstruction + "\n\n"
		selection := projectContextWithPrefix(matches, fallback, nil, prefix)
		packet = selection
		if s.Source == source && (source == "startup" || start.Sub(s.EpochStart) < 250*time.Millisecond) && s.IncludeGlobal == b.IncludeGlobal {
			seen := map[string]bool{}
			for _, m := range s.Selection {
				seen[m.Hash] = true
			}
			packet = projectContextWithPrefix(matches, fallback, seen, prefix)
			if packet.Text == "" {
				return nil, errSkip
			}
		}
		s.Selection = selection.Receipt.Memories
		s.Source = source
		s.EpochStart = start
		s.IncludeGlobal = b.IncludeGlobal
		s.Last = &packet.Receipt
		return s.emission(packet, source), nil
	}, func(tmp, owner string) error {
		if packet.Text == "" {
			return os.Rename(tmp, owner)
		}
		if err := deliver(packet.Text); err != nil {
			return err
		}
		err := os.Rename(tmp, owner)
		if err != nil {
			log.Printf("Could not commit the emitted hook receipt: %v", err)
		}
		return err
	})
}

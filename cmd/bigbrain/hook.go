package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

type sessionPolicy struct {
	Paused           bool `json:"paused"`
	DisableStartup   bool `json:"disable_startup"`
	DisableCompact   bool `json:"disable_compact"`
	ProjectOnly      bool `json:"project_only"`
	DisableBootstrap bool `json:"disable_bootstrap"`
}

type hookEvent struct {
	Session string `json:"session_id"`
	Agent   string `json:"agent_id"`
	Cwd     string `json:"cwd"`
	Event   string `json:"hook_event_name"`
	Source  string `json:"source"`
}

var errSkip = errors.New("hook skipped")

const checkpointInstruction = `BigBrain checkpoint
Before finishing a substantive task, consider whether it produced a durable decision, a verified finding, or a reusable lesson.
If so, include a brief suggestion in your final reply with the exact memory text, its source, and the destination (the current project by default).
Skip routine work and suggestions already shown.
Wait for the user's explicit approval of the proposal before staging or saving it.
After approval, use the BigBrain checkpoint workflow to save the approved text and source.`

func runPluginHook(db string, in io.Reader, out io.Writer) error {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	response := map[string]any{}
	// A slow or malformed host input must not hold up the session. This command
	// handles one event and exits, releasing a blocked stdin reader.
	result := make(chan string, 1)
	go func() {
		var e hookEvent
		data, err := io.ReadAll(io.LimitReader(in, 65537))
		if err != nil || len(data) > 65536 || json.Unmarshal(data, &e) != nil {
			result <- ""
			return
		}
		result <- handlePluginHook(ctx, start, db, e)
	}()
	select {
	case text := <-result:
		if text != "" && ctx.Err() == nil {
			response["hookSpecificOutput"] = map[string]string{"hookEventName": "SessionStart", "additionalContext": text}
		}
	case <-ctx.Done():
	}
	return json.NewEncoder(out).Encode(response)
}

func handlePluginHook(ctx context.Context, start time.Time, db string, e hookEvent) string {
	flush := e.Event == "Stop" || e.Event == "PreCompact"
	if (!flush && (e.Event != "SessionStart" || (e.Source != "startup" && e.Source != "resume" && e.Source != "compact"))) || e.Session == "" || !filepath.IsAbs(e.Cwd) {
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
	if flush {
		ds, err := readState[drafts](b.sessionFile(dir, "drafts"))
		if err == nil {
			for _, d := range ds {
				if d.Manifest != nil && d.Status != "saved" {
					_, _ = saveHandoff(ctx, b, dir, d.ID, d.Revision, false)
					break
				}
			}
		}
		return ""
	}
	if (e.Source == "compact" && policy.DisableCompact) || (e.Source != "compact" && policy.DisableStartup) {
		return ""
	}
	b.IncludeGlobal = !policy.ProjectOnly
	if recalled := hookRecall(ctx, start, b, dir, e.Source, !policy.DisableBootstrap); recalled != "" {
		return checkpointInstruction + "\n\n" + recalled
	}
	return checkpointInstruction
}

func hookRecall(ctx context.Context, start time.Time, b binding, dir, source string, bootstrap bool) string {
	path := b.sessionFile(dir, "recall")
	old, err := readState[recallState](path)
	if err != nil {
		return ""
	}
	input := recallInput{Bootstrap: bootstrap, IDs: old.seeds()}
	matches, fallback, err := recallMatches(ctx, b, dir, input, false)
	if err != nil {
		return ""
	}
	var packet contextPacket
	err = updateState(ctx, path, func(s *recallState) error {
		// Coalesce concurrent deliveries; the host does not supply an event ID.
		if s.EpochStart.After(start) {
			return errSkip
		}
		selection := projectContext(matches, fallback, nil)
		packet = selection
		if s.Source == source && (source == "startup" || start.Sub(s.EpochStart) < 250*time.Millisecond) && s.IncludeGlobal == b.IncludeGlobal {
			seen := map[string]bool{}
			for _, m := range s.Selection {
				seen[m.Hash] = true
			}
			packet = projectContext(matches, fallback, seen)
			if packet.Text == "" {
				return errSkip
			}
		}
		s.Selection = selection.Receipt.Memories
		s.Source = source
		s.EpochStart = start
		s.IncludeGlobal = b.IncludeGlobal
		s.Last = &packet.Receipt
		return nil
	})
	if err != nil {
		return ""
	}
	return packet.Text
}

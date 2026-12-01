package main

import (
	"context"
	"net/http"
	"time"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

type observedHooks map[string]time.Time

type sessionPolicyChange struct {
	SessionID string `json:"session_id,omitempty"`
	Setting   string `json:"setting"`
	Enabled   bool   `json:"enabled"`
}

func (v *viewer) automation(ctx context.Context, b binding, r *http.Request) (any, error) {
	if r.URL.Path == "/api/policy" {
		var req sessionPolicyChange
		if err := protocol.DecodeLearningRequest(r.Body, &req); err != nil {
			return nil, err
		}
		return v.setSessionPolicy(ctx, b, req)
	}
	if r.URL.Path == "/api/preview" {
		return v.previewSessionContext(ctx, b)
	}
	return v.sessionAutomation(ctx, b)
}

func (v *viewer) setSessionPolicy(ctx context.Context, b binding, req sessionPolicyChange) (any, error) {
	if !sessionReviewBinding(b) || req.SessionID != "" && req.SessionID != b.Session {
		return nil, invalid("Reopen Explorer in the session whose policy you want to change.")
	}
	err := updateState(ctx, b.sessionFile(v.dir, "policy"), func(p *sessionPolicy) error {
		switch req.Setting {
		case "paused":
			p.Paused = req.Enabled
		case "startup":
			p.DisableStartup = !req.Enabled
		case "compact":
			p.DisableCompact = !req.Enabled
		case "global":
			p.ProjectOnly = !req.Enabled
		case "bootstrap":
			p.DisableBootstrap = !req.Enabled
		default:
			return invalid("Unknown session policy.")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return v.sessionAutomation(ctx, b)
}

func (v *viewer) previewSessionContext(ctx context.Context, b binding) (contextPacket, error) {
	if !sessionReviewBinding(b) {
		return contextPacket{}, invalid("Open Explorer in a project with a session to preview its context.")
	}
	policy, err := readState[sessionPolicy](b.sessionFile(v.dir, "policy"))
	if err != nil {
		return contextPacket{}, err
	}
	s, err := readState[recallState](b.sessionFile(v.dir, "recall"))
	if err != nil {
		return contextPacket{}, err
	}
	b.IncludeGlobal = b.IncludeGlobal && !policy.ProjectOnly
	in := recallInput{Bootstrap: !policy.DisableBootstrap, IDs: s.seeds()}
	matches, fallback, err := recallMatches(ctx, b, v.dir, in, true)
	if err != nil {
		return contextPacket{}, err
	}
	return projectContext(matches, fallback, nil), nil
}

func (v *viewer) sessionAutomation(ctx context.Context, b binding) (any, error) {
	if !sessionReviewBinding(b) {
		return nil, invalid("Open the viewer in a project with a session ID to inspect automation.")
	}
	policy, err := readState[*sessionPolicy](b.sessionFile(v.dir, "policy"))
	if err != nil {
		return nil, err
	}
	source := "session"
	if policy == nil {
		source = "default"
		policy = &sessionPolicy{}
	}
	s, err := readState[recallState](b.sessionFile(v.dir, "recall"))
	if err != nil {
		return nil, err
	}
	hooks, err := readState[observedHooks](b.sessionFile(v.dir, "hooks"))
	if err != nil {
		return nil, err
	}
	if !b.IncludeGlobal && (s.IncludeGlobal || s.Source == "") {
		s.Last, s.ActivityID = nil, ""
	}
	id, dbErr := daemon.ExistingDatabaseID(b.Database)
	pending, retryable := 0, 0
	err = visitPendingSaves(ctx, b.sessionFile(v.dir, "drafts"), b, func(d handoffDraft) bool {
		pending++
		if !policy.Paused && dbErr == nil && d.Manifest.DatabaseID == id {
			retryable++
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	var deliveries []taskDelivery
	if dbErr == nil {
		deliveries, err = readState[[]taskDelivery](b.taskDeliveries(v.dir, id))
		if err != nil {
			return nil, err
		}
	}
	observed := !hooks["UserPromptSubmit"].IsZero()
	return map[string]any{
		"policy": policy, "policy_source": source, "hooks": hooks,
		"last": s.Last, "last_activity_id": s.ActivityID,
		"prompt_hook_state":  promptHookState(policy.Paused, observed, dbErr == nil),
		"authorized_pending": pending, "retryable_pending": retryable, "hook_retry_limit": 1,
		"task_delivery_limit_reached": len(deliveries) >= maxTaskDeliveries,
	}, nil
}

func promptHookState(paused, observed, databaseAvailable bool) string {
	switch {
	case paused:
		return "paused"
	case !databaseAvailable:
		return "database_unavailable"
	case !observed:
		return "awaiting_host"
	default:
		return "enabled"
	}
}

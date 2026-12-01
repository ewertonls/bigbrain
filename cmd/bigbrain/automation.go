package main

import (
	"context"
	"net/http"
	"time"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

type observedHooks map[string]time.Time

func (v *viewer) automation(ctx context.Context, b binding, r *http.Request) (any, error) {
	if b.Session == "" || b.Scope == "global" || b.ModelsOnly {
		return nil, invalid("Open the viewer in a project with a session ID to inspect automation.")
	}
	path := b.sessionFile(v.dir, "policy")
	if r.URL.Path == "/api/policy" {
		var req struct {
			Setting string `json:"setting"`
			Enabled bool   `json:"enabled"`
		}
		if err := protocol.DecodeLearningRequest(r.Body, &req); err != nil {
			return nil, err
		}
		err := updateState(ctx, path, func(p *sessionPolicy) error {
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
			case "task_intent", "prepare_result":
				if req.Enabled {
					id, err := v.triggerDatabase(b)
					if err != nil {
						return err
					}
					if p.TriggerDatabase != id {
						p.TaskIntent, p.PrepareResult = false, false
						p.TriggerDatabase = id
					}
				}
				if req.Setting == "task_intent" {
					p.TaskIntent = req.Enabled
				} else {
					p.PrepareResult = req.Enabled
				}
			default:
				return invalid("Unknown session policy.")
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if r.URL.Path == "/api/preview" {
		policy, err := readState[sessionPolicy](path)
		if err != nil {
			return nil, err
		}
		s, err := readState[recallState](b.sessionFile(v.dir, "recall"))
		if err != nil {
			return nil, err
		}
		b.IncludeGlobal = b.IncludeGlobal && !policy.ProjectOnly
		in := recallInput{Bootstrap: !policy.DisableBootstrap, IDs: s.seeds()}
		matches, fallback, err := recallMatches(ctx, b, v.dir, in, true)
		if err != nil {
			return nil, err
		}
		return projectContext(matches, fallback, nil), nil
	}
	return v.sessionAutomation(ctx, b)
}

func (v *viewer) triggerDatabase(b binding) (string, error) {
	id, err := daemon.ExistingDatabaseID(b.Database)
	if err != nil {
		return "", err
	}
	if err := v.confirmReviewDatabase(id); err != nil {
		return "", protocol.NewError("DATABASE_MISMATCH", "The session database changed. Reopen Explorer to configure the selected database.")
	}
	return id, nil
}

func (v *viewer) sessionAutomation(ctx context.Context, b binding) (any, error) {
	if b.Session == "" || b.Scope == "global" || b.ModelsOnly {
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
	id, dbErr := v.triggerDatabase(b)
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
	authorized := dbErr == nil && id == policy.TriggerDatabase
	var deliveries []taskDelivery
	if authorized {
		deliveries, err = readState[[]taskDelivery](b.taskDeliveries(v.dir, id))
		if err != nil {
			return nil, err
		}
	}
	observed := !hooks["UserPromptSubmit"].IsZero()
	return map[string]any{
		"policy": policy, "policy_source": source, "hooks": hooks,
		"last": s.Last, "last_activity_id": s.ActivityID,
		"task_intent_state":    triggerState(policy.TaskIntent, policy.Paused, observed, authorized),
		"prepare_result_state": triggerState(policy.PrepareResult, policy.Paused, observed, authorized),
		"authorized_pending": pending, "retryable_pending": retryable, "hook_retry_limit": 1,
		"task_delivery_limit_reached": len(deliveries) >= maxTaskDeliveries,
	}, nil
}

func triggerState(enabled, paused, observed, authorized bool) string {
	switch {
	case !enabled:
		return "disabled"
	case !authorized:
		return "database_unavailable"
	case paused:
		return "paused"
	case !observed:
		return "awaiting_host"
	default:
		return "enabled"
	}
}

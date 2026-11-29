package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

type modelReport struct {
	Scope      string                      `json:"scope"`
	Configured protocol.ModelConfiguration `json:"configured"`
	Daemon     protocol.StatusResult       `json:"daemon"`
	Active     *protocol.ActiveModel       `json:"active"`
	Problem    string                      `json:"problem,omitempty"`
}

func configuredIntent(scope string) protocol.ModelConfiguration {
	cfg, err := modelsettings.Read()
	if err != nil {
		return protocol.ModelConfiguration{State: "invalid_settings", Problem: err.Error(), Model: protocol.ModelIdentity{Source: "unavailable"}, DirectorySource: "unavailable", CutoffSource: "unavailable", VectorEnabled: true, VectorSource: "default"}
	}
	state, b, err := cfg.Describe(scope)
	if err != nil {
		state.State, state.Problem = "incompatible", err.Error()
	} else if b != nil {
		state.State, state.Problem = installedState(b.Inspect())
	}
	return state
}

func getModelStatus(ctx context.Context, db, scope string) modelReport {
	r := modelReport{Scope: scope, Configured: configuredIntent(scope)}
	path, err := databasePath(db)
	if err == nil {
		var client *daemon.Client
		client, err = daemon.Connect(ctx, path, false)
		if err == nil && client == nil {
			r.Daemon.State = "stopped"
			return r
		}
		if client != nil {
			r.Daemon = client.Status()
			var active protocol.ActiveModel
			if err = client.Call(ctx, "model-status", protocol.ModelStatusRequest{Scope: scope}, &active); err == nil {
				r.Active = &active
				return r
			}
		}
	}
	if r.Daemon.State == "" {
		r.Daemon.State = "unavailable"
	}
	r.Problem = err.Error()
	var remote *protocol.Error
	if errors.As(err, &remote) && remote.Code == "INVALID_REQUEST" {
		r.Problem += " Restart the daemon with this BigBrain build to read its model status."
	}
	return r
}

func (r modelReport) text() string {
	var out strings.Builder
	write := func(title string, c protocol.ModelConfiguration) {
		m := c.Model
		fmt.Fprintf(&out, "%s  %s\n", title, c.State)
		name := m.ID
		if name == "" {
			name = "unselected"
			if m.Path != "" {
				name = "local model"
			}
		}
		fmt.Fprintf(&out, "  Model [%s]  %s\n", m.Source, name)
		if m.Repo != "" || m.Revision != "" {
			fmt.Fprintf(&out, "  Repository and revision [%s]  %s @ %s\n", m.IdentitySource, m.Repo, m.Revision)
		}
		if m.Path != "" {
			fmt.Fprintf(&out, "  Model path [%s]  %s\n", m.PathSource, m.Path)
		}
		if m.Format != "" {
			fmt.Fprintln(&out, "  Format ", m.Format)
		}
		fmt.Fprintf(&out, "  Models directory [%s]  %s\n", c.DirectorySource, c.ModelsDirectory)
		value := "unset"
		if c.MinCosine != nil {
			value = fmt.Sprint(*c.MinCosine)
		}
		fmt.Fprintf(&out, "  Minimum cosine [%s]  %s\n  Vectors [%s]  %t\n", c.CutoffSource, value, c.VectorSource, c.VectorEnabled)
		if c.Problem != "" {
			fmt.Fprintln(&out, " ", c.Problem)
		}
	}
	fmt.Fprintln(&out, "Scope ", r.Scope)
	write("Configured intent", r.Configured)
	fmt.Fprintf(&out, "Daemon  %s", r.Daemon.State)
	if r.Daemon.PID > 0 {
		fmt.Fprintf(&out, " (PID %d)", r.Daemon.PID)
	}
	fmt.Fprintln(&out)
	if r.Active != nil {
		write("Active daemon model", r.Active.ModelConfiguration)
		if r.Active.Fallback != "" {
			fmt.Fprintln(&out, "  Associative fallback ", r.Active.Fallback)
		}
	} else {
		fmt.Fprintln(&out, "No live model status.")
		if r.Problem != "" {
			fmt.Fprintln(&out, r.Problem)
		}
	}
	return out.String()
}

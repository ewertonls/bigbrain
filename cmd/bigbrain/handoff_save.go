package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

type frozenHandoff struct {
	DatabaseID string                   `json:"database_id,omitempty"`
	Records    []protocol.RecordRequest `json:"records"`
	IDs        []string                 `json:"ids"`
	Link       *protocol.LinkRequest    `json:"link,omitempty"`
	LinkID     string                   `json:"link_id,omitempty"`
	Confirmed  time.Time                `json:"confirmed,omitempty"`
}

func freeze(d handoffDraft, databaseID string) *frozenHandoff {
	m := &frozenHandoff{DatabaseID: databaseID}
	for i, c := range []*proposedMemory{&d.Content.Memory, d.Content.Evidence} {
		if c != nil {
			suffix := "/decision"
			if i == 1 {
				suffix = "/evidence"
			}
			m.Records = append(m.Records, protocol.RecordRequest{Scope: d.Origin.Scope, Key: d.ID + suffix, Text: c.Text, Type: c.Type, Source: c.Source})
			m.IDs = append(m.IDs, "")
		}
	}
	return m
}

func saveHandoff(ctx context.Context, b binding, dir, id string, revision int, autoStart bool) (handoffDraft, error) {
	return saveHandoffTo(ctx, b, dir, id, revision, autoStart, "")
}

func saveHandoffTo(ctx context.Context, b binding, dir, id string, revision int, autoStart bool, selectedDB string) (handoffDraft, error) {
	path := b.sessionFile(dir, "drafts")
	selectDraft := func(ds drafts) (*handoffDraft, error) {
		i := ds.index(id)
		if i < 0 {
			return nil, invalid("Unknown draft in this binding.")
		}
		d := &ds[i]
		o := d.Origin
		if o.Database != b.Database || o.Scope != b.Scope || o.Workspace != b.Workspace || o.Session != b.Session ||
			o.Agent != b.Agent || d.Revision != revision || d.Status == "dismissed" {
			return nil, invalid("Binding or reviewed revision changed.")
		}
		return d, nil
	}
	ds, err := readState[drafts](path)
	if err != nil {
		return handoffDraft{}, err
	}
	original, err := selectDraft(ds)
	if err != nil {
		return handoffDraft{}, err
	}
	d := *original
	expected := selectedDB
	switch {
	case d.Manifest == nil:
		if !autoStart {
			return d, invalid("No reviewed operation to retry.")
		}
	case d.Manifest.DatabaseID != "":
		if expected != "" && expected != d.Manifest.DatabaseID {
			return d, protocol.NewError("DATABASE_MISMATCH", "Select the database that owns the frozen handoff.")
		}
		expected = d.Manifest.DatabaseID
	case d.Status == "saved":
		return d, nil // Historical receipt only. Its pointer has no verified owner.
	case !autoStart || selectedDB == "":
		return d, protocol.NewError("REVIEW_REQUIRED", "This older handoff has no database identity. Review its contents, then run handoff save with --database-id from the selected database's status.")
	}
	// Serialize changes to the manifest, releasing the lock before each RPC.
	change := func(ctx context.Context, report bool, fn func(*handoffDraft) error) (handoffDraft, error) {
		var d handoffDraft
		err := updateActivity(ctx, b, path, func(ds *drafts) (*activityEvent, error) {
			item, err := selectDraft(*ds)
			if err != nil {
				return nil, err
			}
			if m := item.Manifest; m != nil && m.DatabaseID != "" && m.DatabaseID != expected {
				return nil, protocol.NewError("DATABASE_MISMATCH", "Another save froze this handoff for a different database.")
			}
			if err := fn(item); err != nil {
				return nil, err
			}
			var event *activityEvent
			if report {
				event = item.outcome(revision)
			}
			d = *item
			return event, nil
		})
		return d, err
	}
	// Preserve the last acknowledged step. A retry of the same outcome
	// repairs publication without adding another history entry.
	failed := func(cause error) (handoffDraft, error) {
		// A failed RPC or pointer update may have exhausted the request deadline.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		current, stateErr := change(cleanup, true, func(item *handoffDraft) error {
			if item.Status != "saved" && item.Status != "partial" {
				item.Status = "uncertain"
			}
			return nil
		})
		if stateErr != nil {
			return d, errors.Join(cause, stateErr)
		}
		return current, cause
	}
	if expected != "" {
		if err := daemon.CheckDatabaseIdentity(b.Database, expected); err != nil {
			return d, err // Never start a daemon on a replaced or absent target.
		}
	}
	client, err := daemon.Connect(ctx, b.Database, autoStart)
	if err == nil && client == nil {
		err = protocol.NewError("DAEMON_UNAVAILABLE", "The original daemon is unavailable for retry.")
	}
	if err != nil {
		if d.Manifest != nil && d.Manifest.DatabaseID != "" {
			return failed(err)
		}
		return d, err
	}
	peer := client.Status().DatabaseID
	if expected != "" && expected != peer {
		return d, protocol.NewError("DATABASE_MISMATCH", "The connected daemon does not own the reviewed database.")
	}
	expected = peer
	checkTarget := func() error { return daemon.CheckDatabaseIdentity(b.Database, expected) }
	if d.Manifest == nil || d.Manifest.DatabaseID == "" {
		d, err = change(ctx, false, func(item *handoffDraft) error {
			if err := checkTarget(); err != nil {
				return err
			}
			if item.Manifest == nil || item.Manifest.DatabaseID == "" {
				// The explicit destination on legacy saves authorizes the old
				// requests and keys again. Obtain every ID from this peer.
				frozen := freeze(*item, expected)
				if item.Manifest != nil && !slices.Equal(frozen.Records, item.Manifest.Records) {
					return invalid("The stored handoff requests differ from the reviewed content.")
				}
				item.Manifest, item.Status = frozen, "saving"
			}
			return nil
		})
		if err != nil {
			return d, err
		}
	}
	for d.Status != "saved" {
		m := d.Manifest
		idx := slices.Index(m.IDs, "")
		if idx < 0 && (len(m.IDs) == 1 || m.LinkID != "") {
			d, err = change(ctx, false, func(d *handoffDraft) error {
				if d.Manifest.Confirmed.IsZero() {
					d.Manifest.Confirmed = time.Now().UTC()
				}
				return nil
			})
			if err != nil {
				return failed(err)
			}
			break
		}
		if idx < 0 && m.Link == nil {
			d, err = change(ctx, false, func(d *handoffDraft) error {
				m := d.Manifest
				if m.Link == nil {
					m.Link = &protocol.LinkRequest{Scope: d.Origin.Scope, Key: d.ID + "/link", FromID: m.IDs[0], ToID: m.IDs[1], Kind: "justified_by", Source: d.Content.Evidence.Source, Weight: 1}
				}
				return nil
			})
			if err != nil {
				return failed(err)
			}
			continue
		}
		if err := checkTarget(); err != nil {
			return d, err
		}
		var res protocol.WriteResult
		if idx >= 0 {
			err = client.Call(ctx, "record", m.Records[idx], &res)
		} else {
			err = client.Call(ctx, "link", m.Link, &res)
		}
		if err == nil && res.ID == "" {
			err = protocol.NewError("INVALID_RESPONSE", "Retry the original handoff to recover the missing receipt.")
		}
		if err != nil {
			return failed(err)
		}
		d, err = change(ctx, false, func(d *handoffDraft) error {
			if idx >= 0 {
				d.Manifest.IDs[idx] = res.ID
			} else {
				d.Manifest.LinkID = res.ID
			}
			if d.Status != "saved" {
				d.Status = "partial"
			}
			return nil
		})
		if err != nil {
			return failed(err)
		}
	}
	// Repeating a confirmed save also repairs an interrupted pointer update.
	err = updateState(ctx, b.handoffPointer(dir), func(latest *latestHandoff) error {
		if err := checkTarget(); err != nil {
			return err
		}
		if !latest.At.After(d.Manifest.Confirmed) {
			*latest = latestHandoff{d.Manifest.IDs, d.Origin.Workspace, d.Manifest.Confirmed}
		}
		return nil
	})
	if err != nil && d.Status == "partial" {
		return failed(err)
	}
	if err != nil || d.Status == "saved" {
		return d, err
	}
	saved, err := change(ctx, true, func(d *handoffDraft) error {
		if err := checkTarget(); err != nil {
			return err
		}
		d.Status = "saved"
		return nil
	})
	if err != nil {
		return failed(err)
	}
	return saved, nil
}

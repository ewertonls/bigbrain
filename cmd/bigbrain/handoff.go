package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

const draftBytes = 64 * 1024

type proposedMemory struct {
	Type   string `json:"type"`
	Text   string `json:"text"`
	Source string `json:"source"`
}

type draftContent struct {
	Producer      string          `json:"producer"`
	Memory        proposedMemory  `json:"memory"`
	Evidence      *proposedMemory `json:"evidence,omitempty"`
	OpenQuestions []string        `json:"open_questions,omitempty"`
	NextSteps     []string        `json:"next_steps,omitempty"`
}

type handoffDraft struct {
	ActivityID string         `json:"activity_id,omitempty"`
	Manifest   *frozenHandoff `json:"manifest,omitempty"`
	ID         string         `json:"id"`
	Revision   int            `json:"revision"`
	Status     string         `json:"status"`
	Origin     binding        `json:"origin"`
	Content    draftContent   `json:"content"`
}

type drafts []handoffDraft

func (ds drafts) index(id string) int {
	return slices.IndexFunc(ds, func(d handoffDraft) bool { return d.ID == id })
}

func (d handoffDraft) pendingSave(b binding) bool {
	o := d.Origin
	return d.Manifest != nil && (d.Status == "saving" || d.Status == "partial" || d.Status == "uncertain") &&
		o.Database == b.Database && o.Workspace == b.Workspace && o.Scope == b.Scope && o.Session == b.Session && o.Agent == b.Agent
}

// The history can contain large saved handoffs. Only retain one row at a time.
func visitPendingSaves(ctx context.Context, path string, b binding, visit func(handoffDraft) bool) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	t, err := d.Token()
	if err != nil {
		return err
	}
	if t != nil { // Older empty histories may be stored as null.
		if t != json.Delim('[') {
			return errors.New("invalid handoff history")
		}
		for d.More() {
			if err := ctx.Err(); err != nil {
				return err
			}
			var draft handoffDraft
			if err := d.Decode(&draft); err != nil {
				return err
			}
			if draft.pendingSave(b) && !visit(draft) {
				return nil
			}
		}
		if _, err := d.Token(); err != nil {
			return err
		}
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("invalid trailing handoff history")
	}
	return nil
}

func validateDraft(d handoffDraft) error {
	if !strings.HasPrefix(d.Origin.Scope, "project:") || strings.TrimSpace(d.Content.Producer) == "" {
		return invalid("A draft requires its originating project and producer.")
	}
	for _, m := range []*proposedMemory{&d.Content.Memory, d.Content.Evidence} {
		if m == nil {
			continue
		}
		r := protocol.RecordRequest{Scope: d.Origin.Scope, Key: d.ID, Text: m.Text, Source: m.Source, Type: m.Type}
		if err := r.Validate(); err != nil {
			return err
		}
	}
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if len(data) > draftBytes {
		return invalid("Draft exceeds 64 KiB.")
	}
	return nil
}

func changeDraft(ctx context.Context, path string, b binding, action, id string, revision int, content draftContent) (handoffDraft, error) {
	var result handoffDraft
	err := updateActivity(ctx, b, path, func(ds *drafts) (*activityEvent, error) {
		var event *activityEvent
		switch action {
		case "stage":
			pending := 0
			for _, d := range *ds {
				if d.Status != "saved" && d.Status != "dismissed" {
					pending++
				}
			}
			if pending >= 50 {
				return nil, invalid("Session already has 50 pending drafts.")
			}
			result = handoffDraft{ID: rand.Text(), Revision: 1, Status: "draft", Origin: b, Content: content}
			if err := validateDraft(result); err != nil {
				return nil, err
			}
			*ds = append(*ds, result)
		case "edit", "dismiss":
			i := ds.index(id)
			if i < 0 {
				return nil, invalid("Unknown draft in this binding.")
			}
			d := &(*ds)[i]
			if action == "dismiss" && d.Status == "dismissed" && revision == d.Revision-1 {
				result = *d
				return nil, nil
			}
			if d.Status != "draft" || d.Revision != revision {
				return nil, invalid("Draft revision or status changed. Reload before editing.")
			}
			d.Revision++
			if action == "edit" {
				d.Content = content
				if err := validateDraft(*d); err != nil {
					return nil, err
				}
			} else {
				d.Status = "dismissed"
				event = d.outcome(revision)
			}
			result = *d
		default:
			return nil, invalid("Unknown draft action.")
		}
		return event, nil
	})
	return result, err
}

func decodeDraft(r io.Reader) (draftContent, error) {
	var c draftContent
	data, err := io.ReadAll(io.LimitReader(r, draftBytes+1))
	if err != nil {
		return c, err
	}
	if len(data) > draftBytes {
		return c, invalid("Draft exceeds 64 KiB.")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return c, invalid("Expected one JSON draft.")
	}
	return c, nil
}

func handoffCommand(o *options, args []string) (any, error) {
	if len(args) == 0 {
		return nil, invalid("Choose handoff stage, list, edit or dismiss.")
	}
	action := args[0]
	f := newFlags("handoff " + action)
	o.register(f)
	var p pluginOptions
	p.register(f)
	automatic := f.Bool("automatic", false, "respect paused automatic capture when staging")
	id := f.String("id", "", "draft ID")
	revision := f.Int("revision", 0, "expected draft revision")
	var databaseID string
	if action == "save" {
		f.Func("database-id", "confirm the database ID from status for a reviewed handoff", func(id string) error {
			if strings.TrimSpace(id) == "" {
				return invalid("Supply the nonempty database ID from bigbrain status.")
			}
			databaseID = id
			return nil
		})
	}
	if err := o.parseFlags(f, args[1:]); err != nil {
		return parseError(f, err)
	}
	if p.global || p.session == "" {
		return nil, invalid("A project binding and session ID are required.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := p.bind(ctx, o.db)
	if err != nil {
		return nil, err
	}
	dir, err := p.stateDir()
	if err != nil {
		return nil, err
	}
	if action == "stage" && *automatic {
		policy, err := readState[sessionPolicy](b.sessionFile(dir, "policy"))
		if err != nil {
			return nil, err
		}
		if policy.Paused {
			return nil, invalid("Automatic capture is paused for this session.")
		}
	}
	path := b.sessionFile(dir, "drafts")
	if action == "save" {
		return saveHandoffTo(ctx, b, dir, *id, *revision, true, databaseID)
	}
	if action == "list" {
		ds, err := readState[drafts](path)
		if ds == nil {
			ds = drafts{}
		}
		return ds, err
	}
	var c draftContent
	if action == "stage" || action == "edit" {
		c, err = decodeDraft(os.Stdin)
		if err != nil {
			return nil, err
		}
	}
	return changeDraft(ctx, path, b, action, *id, *revision, c)
}

package main

import (
	"context"
	"crypto/rand"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const activityRetention = 1000
const activityPageSize = 20

type activityEvent struct {
	ID       string    `json:"id"`
	Sequence uint64    `json:"sequence"`
	At       time.Time `json:"at"`
	Session  string    `json:"session_id"`
	Kind     string    `json:"kind"`
	Source   string    `json:"source,omitempty"`
	Count    int       `json:"count,omitempty"`
	Bytes    int       `json:"bytes,omitempty"`
	Revision int       `json:"revision,omitempty"`
}

type activityIntent struct {
	Owner string        `json:"owner"`
	Event activityEvent `json:"event"`
}

func (b binding) activityPath(dir string) string {
	scope := b.Scope
	if b.originProject != "" {
		scope = b.originProject
	}
	return filepath.Join(dir, "activity-"+stateKey(b.Database, scope)+".json")
}

// The project lock serializes intent, owner commit, and publication. No daemon
// call holds either lock. Only writers recover a previously interrupted commit.
func updateActivity[T any](ctx context.Context, b binding, owner string, change func(*T) (*activityEvent, error)) error {
	return commitActivity(ctx, b, owner, change, os.Rename)
}

func commitActivity[T any](ctx context.Context, b binding, owner string, change func(*T) (*activityEvent, error), renameOwner func(string, string) error) error {
	path := b.activityPath(filepath.Dir(owner))
	return withStateLock(ctx, path, func() error {
		if err := recoverActivity(path); err != nil {
			return err
		}
		var pending *activityIntent
		err := withStateLock(ctx, owner, func() error {
			state, err := readState[T](owner)
			if err != nil {
				return err
			}
			event, err := change(&state)
			if err != nil {
				return err
			}
			if event != nil {
				event.Session = b.Session
				pending = &activityIntent{Owner: filepath.Base(owner), Event: *event}
				if err := writeState(path+".pending", pending); err != nil {
					return err
				}
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			return replaceState(owner, state, renameOwner)
		})
		if err != nil || pending == nil {
			return err
		}
		// The operation already committed. Its pending intent survives a
		// publication failure and will be retried before the next write.
		if err := publishActivity(path, pending.Event); err != nil {
			log.Printf("Activity publication pending until the next project write: %v", err)
		}
		return nil
	})
}

func recoverActivity(path string) error {
	next, err := readState[*activityIntent](path + ".pending")
	if err != nil || next == nil {
		return err
	}
	if filepath.Base(next.Owner) != next.Owner {
		return invalid("Invalid activity owner.")
	}
	owner := filepath.Join(filepath.Dir(path), next.Owner)
	committed := false
	switch {
	case strings.HasPrefix(next.Owner, "recall-"):
		state, err := readState[recallState](owner)
		if err != nil {
			return err
		}
		committed = state.ActivityID == next.Event.ID
	case strings.HasPrefix(next.Owner, "drafts-"):
		ds, err := readState[drafts](owner)
		if err != nil {
			return err
		}
		committed = slices.ContainsFunc(ds, func(d handoffDraft) bool { return d.ActivityID == next.Event.ID })
	default:
		return invalid("Invalid activity owner.")
	}
	if committed {
		return publishActivity(path, next.Event)
	}
	return os.Remove(path + ".pending")
}

func publishActivity(path string, event activityEvent) error {
	events, err := readState[[]activityEvent](path)
	if err != nil {
		return err
	}
	// A crash after rename but before clearing the intent can only replay
	// the newest event because all writers recover under the project lock.
	var last activityEvent
	if len(events) > 0 {
		last = events[len(events)-1]
	}
	if last.ID != event.ID {
		event.Sequence = last.Sequence + 1
		events = append(events, event)
		if len(events) > activityRetention {
			events = events[len(events)-activityRetention:]
		}
		if err := writeState(path, events); err != nil {
			return err
		}
	}
	return os.Remove(path + ".pending")
}

func (s *recallState) emission(packet contextPacket, source string) *activityEvent {
	if packet.Text == "" {
		return nil
	}
	s.ActivityID = rand.Text()
	r := packet.Receipt
	return &activityEvent{ID: s.ActivityID, At: r.At, Kind: "context_emitted", Source: source, Count: len(r.Memories), Bytes: r.Bytes}
}

func (d *handoffDraft) outcome(reviewedRevision int) *activityEvent {
	id := stateKey(d.ID, strconv.Itoa(reviewedRevision), d.Status)
	if d.ActivityID == id {
		return nil
	}
	d.ActivityID = id
	return &activityEvent{ID: id, At: time.Now().UTC(), Kind: "handoff_" + d.Status, Revision: reviewedRevision}
}

type activityRequest struct {
	Scope   string `json:"scope"`
	Session string `json:"session_id,omitempty"`
	After   string `json:"after,omitempty"`
}
type activityPage struct {
	Events     []activityEvent `json:"events"`
	Sessions   []string        `json:"sessions,omitzero"` // First page supplies the filter options for this traversal.
	NextCursor string          `json:"next_cursor,omitempty"`
}

func (v *viewer) activity(_ context.Context, q activityRequest) (activityPage, error) {
	page := activityPage{Events: []activityEvent{}}
	if v.binding.ModelsOnly || !strings.HasPrefix(v.binding.Scope, "project:") || q.Scope != v.binding.Scope {
		return page, invalid("Activity requires the bound project.")
	}
	dir := v.dir
	if dir == "" {
		var err error
		dir, err = v.workspace.resolveStateDir(false)
		if err != nil {
			return page, err
		}
	}
	path := v.binding.activityPath(dir)
	events, err := readState[[]activityEvent](path)
	if err != nil {
		return page, err
	}
	// New events stay outside this traversal even as retention prunes old rows.
	var ceiling, before uint64
	if len(events) > 0 {
		ceiling = events[len(events)-1].Sequence
	}
	cursor := func(last uint64) string {
		position := strconv.FormatUint(ceiling, 10) + ":" + strconv.FormatUint(last, 10)
		return position + "." + stateKey(path, q.Session, position)
	}
	if q.After != "" {
		position, _, _ := strings.Cut(q.After, ".")
		high, low, _ := strings.Cut(position, ":")
		var highErr, lowErr error
		ceiling, highErr = strconv.ParseUint(high, 10, 64)
		before, lowErr = strconv.ParseUint(low, 10, 64)
		if highErr != nil || lowErr != nil || before == 0 || before > ceiling || q.After != cursor(before) {
			return page, invalid("Invalid activity cursor for this scope and session.")
		}
	}
	var sessions map[string]bool
	if q.After == "" {
		page.Sessions = []string{}
		sessions = make(map[string]bool)
	}
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Sequence > ceiling {
			continue
		}
		if sessions != nil && e.Session != "" && !sessions[e.Session] {
			sessions[e.Session] = true
			page.Sessions = append(page.Sessions, e.Session)
		}
		if (q.Session != "" && q.Session != e.Session) || (before != 0 && e.Sequence >= before) {
			continue
		}
		if len(page.Events) < activityPageSize {
			page.Events = append(page.Events, e)
		} else if page.NextCursor == "" {
			page.NextCursor = cursor(page.Events[activityPageSize-1].Sequence)
		}
	}
	return page, nil
}

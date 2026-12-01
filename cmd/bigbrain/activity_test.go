package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ewertonls/bigbrain/internal/daemon"
)

func TestActivityPageIsolationAndRetention(t *testing.T) {
	dir := t.TempDir()
	b := binding{Database: "db", Scope: "project:A", Workspace: "tree", Session: "first"}
	v := viewer{binding: b, dir: dir}
	path := b.activityPath(dir)
	at := time.Now().UTC()
	// Fill the existing window in one fixture write. Exercise overflow using
	// the same publication path as a live concurrent insert between pages.
	initial := make([]activityEvent, activityRetention)
	for i := range initial {
		initial[i] = activityEvent{ID: fmt.Sprint(i + 1), Sequence: uint64(i + 1), At: at, Session: "first"}
	}
	initial[0].Session = "oldest-only"
	if err := writeState(path, initial); err != nil {
		t.Fatal(err)
	}
	q := activityRequest{Scope: b.Scope, Session: b.Session}
	first, err := v.activity(t.Context(), q)
	if err != nil || len(first.Events) != 20 || first.Events[0].Sequence != 1000 || first.NextCursor == "" {
		t.Fatalf("first page: %+v, %v", first, err)
	}
	if !slices.Equal(first.Sessions, []string{"first", "oldest-only"}) {
		t.Fatalf("first-page session options: %v", first.Sessions)
	}
	other := b
	other.Session = "second"
	err = updateActivity(t.Context(), other, other.sessionFile(dir, "recall"), func(s *recallState) (*activityEvent, error) {
		return s.emission(contextPacket{Text: "new", Receipt: recallReceipt{At: at, Bytes: 3}}, "manual"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	q.After = first.NextCursor
	expected := uint64(980)
	for q.After != "" {
		page, err := v.activity(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		if page.Sessions != nil {
			t.Fatalf("continuation replaced the first page's session options: %v", page.Sessions)
		}
		for _, e := range page.Events {
			if e.Sequence != expected {
				t.Fatalf("got sequence %d want %d", e.Sequence, expected)
			}
			expected--
		}
		q.After = page.NextCursor
	}
	if expected != 1 {
		t.Fatalf("expected oldest retained sequence 2; ended before %d", expected)
	}
	q.After = first.NextCursor
	q.Session = "second"
	if _, err = v.activity(t.Context(), q); err == nil {
		t.Fatal("cursor reused across sessions")
	}
	for _, key := range []string{"project:B", "global"} {
		if _, err = v.activity(t.Context(), activityRequest{Scope: key}); err == nil {
			t.Fatal("read outside bound project")
		}
	}
	for _, other := range []binding{{Database: "db", Scope: "project:B", Session: "first"}, {Database: "other-db", Scope: b.Scope, Session: "first"}} {
		view := viewer{binding: other, dir: dir}
		page, err := view.activity(t.Context(), activityRequest{Scope: other.Scope, Session: "first"})
		if err != nil || len(page.Events)+len(page.Sessions) != 0 {
			t.Fatal("leaked another history", page, err)
		}
		if _, err = view.activity(t.Context(), activityRequest{Scope: other.Scope, Session: "first", After: first.NextCursor}); err == nil {
			t.Fatal("accepted foreign cursor")
		}
	}
}

func TestActivityConcurrentWorktrees(t *testing.T) {
	dir := t.TempDir()
	ctx := t.Context()
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			b := binding{Database: "db", Scope: "project:A", Session: fmt.Sprint(i % 3), Workspace: fmt.Sprint(i % 2)}
			err := updateActivity(ctx, b, b.sessionFile(dir, "recall"), func(s *recallState) (*activityEvent, error) {
				p := contextPacket{Text: "private body", Receipt: recallReceipt{At: time.Now().UTC(), Bytes: 12}}
				return s.emission(p, "manual"), nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	b := binding{Database: "db", Scope: "project:A"}
	events, err := readState[[]activityEvent](b.activityPath(dir))
	if err != nil || len(events) != 24 {
		t.Fatalf("events %d: %v", len(events), err)
	}
	seen := map[string]bool{}
	for i, e := range events {
		if seen[e.ID] || e.Sequence != uint64(i+1) {
			t.Fatalf("duplicate ID or sequence: %+v", e)
		}
		seen[e.ID] = true
	}
}

func TestActivityRecoversOnlyCommittedOwnersOnWrite(t *testing.T) {
	for _, kind := range []string{"recall", "drafts"} {
		for _, crash := range []string{"before-owner", "after-owner", "after-publication"} {
			t.Run(kind+"/"+crash, func(t *testing.T) {
				dir := t.TempDir()
				b := binding{Database: "db", Scope: "project:A", Workspace: "w", Session: "s"}
				owner, path := b.sessionFile(dir, kind), b.activityPath(dir)
				e := activityEvent{ID: "intent", Session: b.Session, Kind: "context_emitted", At: time.Now().UTC()}
				if kind == "drafts" {
					e.Kind = "handoff_saved"
				}
				intent := activityIntent{filepath.Base(owner), e}
				if err := writeState(path+".pending", intent); err != nil {
					t.Fatal(err)
				}
				if crash != "before-owner" {
					var state any = recallState{ActivityID: e.ID, Last: &recallReceipt{Hash: "PRIVATE"}}
					if kind == "drafts" {
						state = drafts{{ActivityID: e.ID, Content: draftContent{Producer: "PRIVATE"}}}
					}
					if err := writeState(owner, state); err != nil {
						t.Fatal(err)
					}
				}
				if crash == "after-publication" {
					e.Sequence = 1
					if err := writeState(path, []activityEvent{e}); err != nil {
						t.Fatal(err)
					}
				}
				v := viewer{binding: b, dir: dir}
				page, err := v.activity(t.Context(), activityRequest{Scope: b.Scope})
				if err != nil || (len(page.Events) == 1) != (crash == "after-publication") {
					t.Fatal("read published pending state", page, err)
				}
				if _, err := os.Stat(path + ".pending"); err != nil {
					t.Fatal("read cleared pending", err)
				}
				b.Session = "other"
				if err := updateActivity(t.Context(), b, b.sessionFile(dir, "recall"), func(*recallState) (*activityEvent, error) { return nil, nil }); err != nil {
					t.Fatal(err)
				}
				page, err = v.activity(t.Context(), activityRequest{Scope: b.Scope})
				if err != nil || len(page.Events) != map[string]int{"before-owner": 0, "after-owner": 1, "after-publication": 1}[crash] {
					t.Fatal(page, err)
				}
				if _, err := os.Stat(path + ".pending"); !os.IsNotExist(err) {
					t.Fatal("intent survived recovery")
				}
				data, _ := os.ReadFile(path)
				if bytes.Contains(data, []byte("PRIVATE")) {
					t.Fatal("private owner content in history")
				}
			})
		}
	}
}

func TestUnacknowledgedHandoffOutcomeIsRecordedOnce(t *testing.T) {
	dir := t.TempDir()
	b := binding{Database: filepath.Join(dir, "stopped-db"), Scope: "project:A", Workspace: "w", Session: "same-chat"}
	d := handoffDraft{ID: "d", Revision: 3, Origin: b, Status: "saving", Content: draftContent{Memory: proposedMemory{Text: "PRIVATE"}}}
	d.Manifest = freeze(d, automationDatabase(t, b.Database))
	if err := writeState(b.sessionFile(dir, "drafts"), drafts{d}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := saveHandoff(t.Context(), b, dir, d.ID, d.Revision, false)
		if err == nil || got.Status != "uncertain" {
			t.Fatalf("stopped daemon retry: %+v, %v", got, err)
		}
	}
	items, err := readState[[]activityEvent](b.activityPath(dir))
	if err != nil || len(items) != 1 || items[0].Kind != "handoff_uncertain" || items[0].Revision != 3 {
		t.Fatal(items, err)
	}
}

func TestActivityRecordsPartialHandoffAfterPointerTimeout(t *testing.T) {
	dir := t.TempDir()
	b := binding{Database: filepath.Join(dir, "db"), Scope: "project:A", Session: "chat"}
	stopped := make(chan error, 1)
	go func() { stopped <- daemon.Serve(b.Database) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := daemon.Shutdown(ctx, b.Database); err != nil {
			t.Error(err)
		}
		select {
		case err := <-stopped:
			if err != nil {
				t.Error(err)
			}
		case <-ctx.Done():
			t.Error(ctx.Err())
		}
	})
	start, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var info string
	for start.Err() == nil {
		client, err := daemon.Connect(start, b.Database, false)
		if err == nil && client != nil {
			info = client.Status().DatabaseID
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if info == "" {
		t.Fatal("original test daemon did not start")
	}
	d := handoffDraft{ID: "reviewed", Revision: 1, Status: "partial", Origin: b,
		Manifest: &frozenHandoff{DatabaseID: info, IDs: []string{"acknowledged"}}}
	if err := writeState(b.sessionFile(dir, "drafts"), drafts{d}); err != nil {
		t.Fatal(err)
	}
	err := withStateLock(t.Context(), b.handoffPointer(dir), func() error {
		for range 2 {
			ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
			got, err := saveHandoff(ctx, b, dir, d.ID, d.Revision, true)
			cancel()
			if !errors.Is(err, context.DeadlineExceeded) || got.Status != "partial" {
				t.Fatalf("save under contention: %q, %v", got.Status, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := saveHandoff(t.Context(), b, dir, d.ID, d.Revision, true); err != nil {
		t.Fatal(err)
	}
	events, err := readState[[]activityEvent](b.activityPath(dir))
	if err != nil || len(events) != 2 || events[0].Kind != "handoff_partial" || events[1].Kind != "handoff_saved" {
		t.Fatalf("outcomes after retry: %+v, %v", events, err)
	}
}

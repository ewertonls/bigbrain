package store

import (
	"strconv"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestReadApplicationByDecisionOrExactEvent(t *testing.T) {
	f := newApplicationFixture(t)
	seen, err := f.db.RecordApplication(f.use)
	if err != nil {
		t.Fatal(err)
	}
	read := protocol.ApplicationReadRequest{Scope: f.use.Scope, ApplicationID: f.use.ApplicationID}
	page, err := f.db.ReadApplication(read)
	if err != nil || len(page.Events) != 1 || page.Events[0].ID != seen.ID || !page.Events[0].Current {
		t.Fatalf("initial event: %+v, %v", page, err)
	}
	applied := f.use
	applied.Key, applied.State, applied.PreviousEventID = "apply-now", "applied", &seen.ID
	applied.RecordedAt = "2026-11-29T08:00:00Z"
	last, err := f.db.RecordApplication(applied)
	if err != nil {
		t.Fatal(err)
	}
	page, err = f.db.ReadApplication(read)
	if err != nil || len(page.Events) != 2 || page.Events[0].ID != seen.ID || page.Events[0].Current ||
		page.Events[1].ID != last.ID || !page.Events[1].Current || *page.Events[1].PreviousEventID != seen.ID {
		t.Fatalf("bounded transition chain: %+v, %v", page, err)
	}
	// Prior attempts can exhaust the episode envelope before the first
	// application. A point read still resolves both the event and its owner.
	padding := protocol.AttemptRecordRequest{Scope: read.Scope, ExperienceID: f.use.ExperienceID,
		Approach: strings.Repeat("&", 7800), EvidenceIDs: []string{}}
	for i := range 24 {
		padding.Key = "large-attempt-" + strconv.Itoa(i)
		if _, err := f.db.RecordAttempt(padding); err != nil {
			t.Fatal(err)
		}
	}
	episode, err := f.db.ReadExperience(protocol.ExperienceReadRequest{Scope: read.Scope, ID: f.use.ExperienceID})
	if err != nil || !episode.Truncated || len(episode.Applications) != 0 {
		t.Fatalf("expected complete events to be omitted from the episode: %v, %v", episode.Truncated, err)
	}
	for _, tc := range []struct {
		id      string
		current bool
	}{{seen.ID, false}, {last.ID, true}} {
		r := protocol.ApplicationReadRequest{Scope: read.Scope, EventID: tc.id}
		exact, err := f.db.ReadApplication(r)
		if err != nil || len(exact.Events) != 1 || exact.Events[0].ID != tc.id || exact.Events[0].Current != tc.current {
			t.Fatalf("exact event %s: %+v, %v", tc.id, exact, err)
		}
	}
	_, absent := f.db.ReadApplication(protocol.ApplicationReadRequest{Scope: read.Scope, EventID: "unknown"})
	requireCode(t, absent, "NOT_FOUND")
	for _, r := range []protocol.ApplicationReadRequest{{Scope: "project:B", ApplicationID: read.ApplicationID}, {Scope: "project:B", EventID: seen.ID}} {
		_, hidden := f.db.ReadApplication(r)
		requireCode(t, hidden, "NOT_FOUND")
		if hidden.Error() != absent.Error() {
			t.Fatal("foreign lookup distinguishes hidden and missing IDs")
		}
	}
	spikeQuery(t, f.db, "MATCH (e:LearningExperience {scope:$scope,id:$id}) DELETE e;",
		map[string]any{"scope": read.Scope, "id": f.use.ExperienceID})
	_, err = f.db.ReadApplication(read)
	requireCode(t, err, "NOT_FOUND")
}

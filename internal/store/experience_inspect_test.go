package store

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestListExperiencesScopedCursorAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "experiences.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	r := experienceFixture()
	var ties []string
	var newest, oldest string
	for i := 0; i < 13; i++ {
		r.Key, r.TaskID = "record-"+strconv.Itoa(i), "task-"+strconv.Itoa(i)
		stamp := "2026-11-30T12:00:00.1Z"
		switch i {
		case 10:
			stamp = "2026-11-30T12:00:00Z"
		case 11:
			stamp = "2026-11-30T12:00:00.11Z"
		case 12:
			r.Scope = "project:B"
		}
		ep, err := db.StartExperience(r)
		if err != nil {
			t.Fatal(err)
		}
		spikeQuery(t, db, "MATCH(e:LearningExperience{id:$id}) SET e.recorded_at=$stamp;", map[string]any{"id": ep.ID, "stamp": stamp})
		switch {
		case i < 10:
			ties = append(ties, ep.ID)
		case i == 10:
			oldest = ep.ID
		case i == 11:
			newest = ep.ID
		}
	}
	slices.Sort(ties)
	want := append([]string{newest}, ties...)
	want = append(want, oldest)
	request := protocol.ExperienceListRequest{Scope: "project:A", Limit: 3}
	var got []string
	for {
		page, err := db.ListExperiences(request)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Experiences) != 3 {
			t.Fatalf("page %d: %+v", len(got), page)
		}
		for _, entry := range page.Experiences {
			if entry.Goal != r.Goal || entry.StartedAt != "2026-11-30T15:00:00Z" || !strings.HasPrefix(entry.TaskID, "task-") {
				t.Fatalf("summary: %+v", entry)
			}
			got = append(got, entry.ID)
		}
		if page.NextCursor == "" {
			break
		}
		if len(got) == 3 {
			_, err := db.ListExperiences(protocol.ExperienceListRequest{Scope: "project:B", Cursor: page.NextCursor})
			requireCode(t, err, "INVALID_REQUEST")
			if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: request.Scope, Key: "remove-boundary", ID: got[2]}); err != nil {
				t.Fatal(err)
			}
			db.Close()
			db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
		}
		request.Cursor = page.NextCursor
	}
	if !slices.Equal(got, want) {
		t.Fatalf("pages: %v, want %v", got, want)
	}
	page, err := db.ListExperiences(protocol.ExperienceListRequest{Scope: "project:A"})
	if err != nil || len(page.Experiences) != protocol.DefaultQueryLimit || page.NextCursor == "" {
		t.Fatalf("default page: %+v %v", page, err)
	}
	_, err = db.ListExperiences(protocol.ExperienceListRequest{Scope: "global"})
	requireCode(t, err, "INVALID_SCOPE")
}

func TestInspectExperienceExactReviewedCandidateHistory(t *testing.T) {
	q, change := pendingRevision(t)
	request := protocol.ExperienceReadRequest{Scope: q.review.Scope, ID: q.episode}
	find := func(id string) protocol.ExperienceCandidate {
		t.Helper()
		got, err := q.db.InspectExperience(request)
		if err != nil || got.CandidatesTruncated {
			t.Fatalf("inspect: %+v %v", got, err)
		}
		old, err := q.db.ReadExperience(request)
		if err != nil || !reflect.DeepEqual(old, got.ExperienceReadResult) {
			t.Fatalf("timeline differs: %+v %v", old, err)
		}
		for _, c := range got.Candidates {
			if c.ID == id {
				return c
			}
		}
		t.Fatalf("candidate %s missing: %+v", id, got.Candidates)
		return protocol.ExperienceCandidate{}
	}
	first := find(q.review.ProposalID)
	if first.Status != "qualified" || first.KnowledgeID != change.KnowledgeID || first.Revision != 1 || first.Statement != q.proposal.Statement {
		t.Fatalf("first review: %+v", first)
	}
	if pending := find(*change.ProposalID); pending.Status != "candidate" || pending.KnowledgeID != "" || pending.Revision != 0 {
		t.Fatalf("unreviewed draft: %+v", pending)
	}
	if _, err := q.db.ReviseKnowledge(change); err != nil {
		t.Fatal(err)
	}
	restore := restoreRequest(t, q, change.KnowledgeID, 2, 1, "restore-earlier-check")
	if _, err := q.db.ReviseKnowledge(restore); err != nil {
		t.Fatal(err)
	}
	check := find(*change.ProposalID)
	if check.Revision != 2 || check.Status != "qualified" || first != find(q.review.ProposalID) {
		t.Fatalf("accepted revision link changed: %+v", check)
	}
	_, err := q.db.InspectExperience(protocol.ExperienceReadRequest{ID: q.episode, Scope: "project:B"})
	requireCode(t, err, "NOT_FOUND")
	_, err = q.db.InspectExperience(protocol.ExperienceReadRequest{ID: q.episode, Scope: "global"})
	requireCode(t, err, "INVALID_SCOPE")
	// A matching ordinal and local grant alone cannot attribute an unrelated
	// reviewed body to the candidate.
	spikeQuery(t, q.db, "MATCH(v:LearningRevision{id:$id}) SET v.payload=replace(v.payload,$old,$new);", map[string]any{"id": first.KnowledgeID, "old": first.Statement, "new": "A different reviewed statement."})
	if changed := find(q.review.ProposalID); changed.Status != "unknown" || changed.KnowledgeID != "" {
		t.Fatalf("incorrect association: %+v", changed)
	}
}

func TestExperienceListResponseBudget(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "wide.lbug"), raceSafeMaxDBSize)
	row := experienceFixture()
	row.Goal = strings.Repeat("界", 7900)
	for i := range 55 {
		row.Key = "episode-" + strconv.Itoa(i)
		if _, err := db.StartExperience(row); err != nil {
			t.Fatal(err)
		}
	}
	request := protocol.ExperienceListRequest{Scope: row.Scope, Limit: 100}
	page, err := db.ListExperiences(request)
	var envelope bytes.Buffer
	if err != nil || page.NextCursor == "" || len(page.Experiences) == 0 || protocol.Encode(&envelope, page, nil) != nil || envelope.Len() > protocol.MaxLearningResponseBytes {
		t.Fatalf("page count=%d bytes=%d err=%v", len(page.Experiences), envelope.Len(), err)
	}
	request.Cursor = page.NextCursor
	rest, err := db.ListExperiences(request)
	if err != nil || len(page.Experiences)+len(rest.Experiences) != 55 || rest.NextCursor != "" {
		t.Fatalf("resume wide pages: %d, err=%v", len(rest.Experiences), err)
	}
}

func TestInspectExperienceRejectsForeignStoredIdentity(t *testing.T) {
	q := newQualificationFixture(t, nil)
	record := experienceFixture().Record(q.episode)
	record.Scope = "project:B"
	record.Goal = "Private other workspace goal"
	raw, _ := json.Marshal(record)
	spikeQuery(t, q.db, "MATCH(e:LearningExperience{id:$id}) SET e.payload=$raw;", map[string]any{"id": q.episode, "raw": string(raw)})
	request := protocol.ExperienceReadRequest{Scope: q.review.Scope, ID: q.episode}
	view, err := q.db.InspectExperience(request)
	if err == nil || bytes.Contains(view.Experience, []byte(record.Goal)) {
		t.Fatalf("foreign stored record exposed: %+v %v", view, err)
	}
	page, err := q.db.ListExperiences(protocol.ExperienceListRequest{Scope: q.review.Scope})
	if err == nil || len(page.Experiences) != 0 {
		t.Fatalf("foreign listing: %+v %v", page, err)
	}
}

func TestInspectExperienceBoundsCandidatesAndTimelineIndependently(t *testing.T) {
	q := newQualificationFixture(t, nil)
	var records [][]string
	for i := range inspectCandidateLimit + 1 {
		id := "draft-" + strconv.Itoa(i)
		p := q.proposal.Record(id)
		p.Statement = strings.Repeat("x", 7600)
		p.SupportingEvidenceIDs = []string{}
		payload, err := protocol.CanonicalLearningJSON(p)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, []string{id, string(payload)})
	}
	spikeQuery(t, q.db, `UNWIND CAST($records AS STRING[][]) AS row CREATE (:Memory{id:row[1],scope:$scope,memory_type:'lesson_proposal',
status:'active',proposal_origin:'structured',candidate_experience_id:$episode,candidate_support_count:1,candidate_contrary_count:0,candidate_payload:row[2]});`,
		map[string]any{"records": records, "scope": q.review.Scope, "episode": q.episode})
	assessment := historyAssessment(q.review.Scope, "experience", q.episode, "check")
	assessment.Verification.CheckDescription = strings.Repeat("<", 7900)
	for i := range 24 {
		assessment.Key = "observation-" + strconv.Itoa(i)
		assessment.ExecutionID = assessment.Key
		if _, err := q.db.AssessOutcome(assessment); err != nil {
			t.Fatal(err)
		}
	}
	request := protocol.ExperienceReadRequest{Scope: q.review.Scope, ID: q.episode}
	view, err := q.db.InspectExperience(request)
	if err != nil || len(view.Candidates) != inspectCandidateLimit || !view.CandidatesTruncated || !view.Truncated || len(view.Assessments) == 0 {
		t.Fatalf("candidates=%d truncated=%v history=%v assessments=%d err=%v", len(view.Candidates), view.CandidatesTruncated, view.Truncated, len(view.Assessments), err)
	}
	var encoded bytes.Buffer
	if err := protocol.Encode(&encoded, view, nil); err != nil || encoded.Len() > protocol.MaxLearningResponseBytes {
		t.Fatalf("inspection encoded %d bytes: %v", encoded.Len(), err)
	}
	legacy, err := q.db.ReadExperience(request)
	if err != nil || len(legacy.Assessments) <= len(view.Assessments) {
		t.Fatalf("timeline budget changed for legacy reader: %d assessments, err=%v", len(legacy.Assessments), err)
	}
}

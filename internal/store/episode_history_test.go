package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestApplicationHistoryScopesUtilityAndDeletion(t *testing.T) {
	q := newQualificationFixture(t, nil)
	db := q.db
	policy := `{"policy_version":"assisted-v1","grants":[{"scope":"project:A","reviewer":"operator","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]},{"scope":"project:B","reviewer":"operator","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]}]}`
	if err := os.WriteFile(filepath.Join(filepath.Dir(q.path), "review-policy.json"), []byte(policy), 0600); err != nil {
		t.Fatal(err)
	}
	type episodeFixture struct {
		scope, episode, source string
		seen, applied          protocol.ApplicationRecordRequest
		seenID, appliedID      string
		assessment             protocol.OutcomeAssessRequest
	}
	setup := func(scope string) episodeFixture {
		t.Helper()
		f := episodeFixture{scope: scope}
		review := q.review
		source, err := db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: scope, Key: scope + "-evidence", Text: "Applied evaluation " + scope, Source: "Independent operator", Origin: "user_statement", EvidenceGroupID: "trial", ObservedAt: "2026-11-30T12:00:00Z"})
		if err != nil {
			t.Fatal(err)
		}
		f.source = source.ID
		other, err := db.RecordEvidence(protocol.EvidenceRecordRequest{Scope: scope, Key: scope + "-second", Text: "Retry counter rose", Source: "Runner", Origin: "tool_result", EvidenceGroupID: "second-check", ObservedAt: "2026-11-30T12:01:00Z"})
		if err != nil {
			t.Fatal(err)
		}
		utilityEvidence := []string{source.ID, other.ID}
		start := experienceFixture(source.ID)
		start.Scope, start.Key = scope, scope+"-episode"
		episode, err := db.StartExperience(start)
		if err != nil {
			t.Fatal(err)
		}
		f.episode = episode.ID
		if scope != "project:A" {
			prep, err := db.PrepareLearning(protocol.LearningPrepareRequest{Scope: scope, ExperienceID: f.episode})
			if err != nil {
				t.Fatal(err)
			}
			p := q.proposal
			p.Key, p.Scope, p.ExperienceID, p.SourceSnapshot = scope+"-candidate", scope, f.episode, prep.SourceSnapshot
			p.SupportingEvidenceIDs, p.ContraryEvidenceIDs = []string{source.ID}, []string{}
			saved, err := db.SubmitLearning(p)
			if err != nil {
				t.Fatal(err)
			}
			review.Key, review.Scope, review.ProposalID, review.SourceSnapshot = scope+"-qualify", scope, saved.ID, prep.SourceSnapshot
		}
		knowledge, err := db.QualifyKnowledge(review)
		if err != nil {
			t.Fatal(err)
		}
		attempt, err := db.RecordAttempt(protocol.AttemptRecordRequest{Scope: scope, Key: scope + "-attempt", ExperienceID: f.episode, Approach: "Use revision 1", EvidenceIDs: utilityEvidence})
		if err != nil {
			t.Fatal(err)
		}
		f.seen = protocol.ApplicationRecordRequest{Scope: scope, Key: scope + "-seen", ApplicationID: "shared-decision", ExperienceID: f.episode, AttemptID: attempt.ID, KnowledgeID: knowledge.ID, KnowledgeRevision: 1, State: "seen", ContextFingerprint: "recorded-context", RecordedAt: start.StartedAt, TransitionReason: "Reviewer delivered guidance"}
		event, err := db.RecordApplication(f.seen)
		if err != nil {
			t.Fatal(err)
		}
		f.seenID = event.ID
		f.applied = f.seen
		f.applied.Key, f.applied.State, f.applied.PreviousEventID, f.applied.TransitionReason = scope+"-applied", "applied", &event.ID, "Operator used this revision"
		applied, err := db.RecordApplication(f.applied)
		if err != nil {
			t.Fatal(err)
		}
		f.appliedID = applied.ID
		f.assessment = historyAssessment(scope, "application", f.seen.ApplicationID, scope+"-assessment")
		f.assessment.Utility, f.assessment.UtilityAssessor, f.assessment.UtilityRationale, f.assessment.UtilityEvidenceIDs = "harmful", new("Operator"), new("Step increased the retry count"), utilityEvidence
		if _, err := db.AssessOutcome(f.assessment); err != nil {
			t.Fatal(err)
		}
		return f
	}
	a, b := setup("project:A"), setup("project:B")
	db.Close()
	db = openTestStoreWithMaxDBSize(t, q.path, raceSafeMaxDBSize)
	read := func(f episodeFixture) protocol.ExperienceReadResult {
		t.Helper()
		read, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: f.scope, ID: f.episode})
		if err != nil || read.Truncated {
			t.Fatalf("episode history partial=%v, err=%v", read.Truncated, err)
		}
		return read
	}
	assertHistory := func(f episodeFixture, want string) {
		t.Helper()
		page := read(f)
		if len(page.Applications) != 2 || len(page.Assessments) != 1 {
			t.Fatalf("wrong history size %d/%d", len(page.Applications), len(page.Assessments))
		}
		for i, id := range []string{f.seenID, f.appliedID} {
			var event protocol.ApplicationReadRecord
			if err := json.Unmarshal(page.Applications[i], &event); err != nil || event.ID != id || event.ApplicationID != f.seen.ApplicationID || event.Current != (i == 1) || event.Scope != f.scope || event.KnowledgeID != f.applied.KnowledgeID || event.KnowledgeRevision != 1 {
				t.Fatalf("incorrect scoped event: %+v, %v", event, err)
			}
		}
		var result protocol.OutcomeReadRecord
		if err := json.Unmarshal(page.Assessments[0], &result); err != nil || !result.Effective || result.Utility != "harmful" || result.EffectiveUtility != want || result.Result != "success" || result.Scope != f.scope {
			t.Fatalf("historical and supported utility: %+v, %v", result, err)
		}
	}
	assertHistory(a, "harmful")
	assertHistory(b, "harmful")
	prepare := func(f episodeFixture) protocol.LearningPrepareResult {
		t.Helper()
		got, err := db.PrepareLearning(protocol.LearningPrepareRequest{Scope: f.scope, ExperienceID: f.episode})
		if err != nil || got.Truncated {
			t.Fatalf("prepare partial=%v, err=%v", got.Truncated, err)
		}
		return got
	}
	first := prepare(a)
	wire, _ := json.Marshal(first.Records)
	if bytes.Contains(wire, []byte(a.seenID)) {
		// The application points at its predecessor; only a complete event
		// object would duplicate the consideration.
		for _, raw := range first.Records {
			var id struct{ ID string }
			if err := json.Unmarshal(raw, &id); err != nil || id.ID == a.seenID {
				t.Fatal("bundle included superseded exposure")
			}
		}
	}
	if !bytes.Contains(wire, []byte(a.appliedID)) || bytes.Contains(wire, []byte(b.appliedID)) {
		t.Fatal("bundle omitted assessed use or revealed foreign use")
	}
	irrelevant := a.seen
	irrelevant.TransitionReason = strings.Repeat("<", 7900)
	for i := range 24 {
		irrelevant.Key = fmt.Sprintf("unassessed-%d", i)
		irrelevant.ApplicationID = irrelevant.Key
		if _, err := db.RecordApplication(irrelevant); err != nil {
			t.Fatal(err)
		}
	}
	bounded, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: a.scope, ID: a.episode})
	var frame bytes.Buffer
	if err != nil {
		t.Fatal(err)
	}
	if err := protocol.Encode(&frame, bounded, nil); err != nil || !bounded.Truncated || frame.Len() > protocol.MaxLearningResponseBytes || len(bounded.Applications) >= 26 {
		t.Fatalf("unbounded or incorrectly shortened application history: %d bytes %d events, %v", frame.Len(), len(bounded.Applications), err)
	}
	if after := prepare(a); after.SourceSnapshot != first.SourceSnapshot {
		t.Fatal("unassessed exposure changed material fingerprint")
	}
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{Scope: a.scope, Key: "invalidate-utility", ID: a.source}, Reason: "Different run", Source: "Operator"}); err != nil {
		t.Fatal(err)
	}
	after := prepare(a)
	if after.SourceSnapshot == first.SourceSnapshot || !bytes.Contains(joinedBundleRecords(after), []byte(`"effective_utility":"unknown"`)) {
		t.Fatal("unsupported utility remained effective")
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: a.scope, Key: "delete-utility", ID: a.source}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(joinedBundleRecords(prepare(a)), []byte(`"effective_utility":"unknown"`)) {
		t.Fatal("erased utility evidence still counted")
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: a.scope, Key: "erase-episode", ID: a.episode}); err != nil {
		t.Fatal(err)
	}
	for _, r := range []protocol.ApplicationRecordRequest{a.seen, a.applied, irrelevant} {
		_, err := db.RecordApplication(r)
		requireCode(t, err, "RESOURCE_DELETED")
	}
	_, err = db.AssessOutcome(a.assessment)
	requireCode(t, err, "RESOURCE_DELETED")
	for _, table := range []string{"LearningApplication", "LearningApplicationEvent", "LearningOutcome"} {
		requireSpikeRows(t, db, "MATCH (n:"+table+" {scope:'project:A'}) RETURN count(n);", nil, []any{int64(0)})
	}
	assertHistory(b, "harmful")
	if got, err := db.RecordApplication(b.applied); err != nil || !got.Replayed || got.ID != b.appliedID {
		t.Fatalf("other project's application receipt changed: %+v, %v", got, err)
	}
	if got, err := db.AssessOutcome(b.assessment); err != nil || !got.Replayed {
		t.Fatalf("other project's assessment receipt changed: %+v, %v", got, err)
	}
}

func TestBundleFiltersAssessmentCorrectionsBeforeBudget(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "corrections.lbug"), raceSafeMaxDBSize)
	start := experienceFixture()
	episode, err := db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	r := historyAssessment(start.Scope, "experience", episode.ID, "first")
	r.Verification.CheckDescription = strings.Repeat("<", 7900)
	var head string
	for i := range 25 {
		r.Key = fmt.Sprintf("correction-%02d", i)
		if i > 0 {
			r.SupersedesAssessmentID = &head
		}
		got, err := db.AssessOutcome(r)
		if err != nil {
			t.Fatal(err)
		}
		head = got.ID
	}
	history, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: start.Scope, ID: episode.ID})
	if err != nil || !history.Truncated {
		t.Fatalf("public history partial=%v, err=%v", history.Truncated, err)
	}
	bundle, err := db.PrepareLearning(protocol.LearningPrepareRequest{Scope: start.Scope, ExperienceID: episode.ID})
	if err != nil || bundle.Truncated || len(bundle.Records) != 2 {
		t.Fatalf("filtered material bundle partial=%v rows=%d err=%v", bundle.Truncated, len(bundle.Records), err)
	}
	if !bytes.Contains(joinedBundleRecords(bundle), []byte(head)) {
		t.Fatal("latest assessment missing from complete material")
	}
}

func historyAssessment(scope, kind, id, key string) protocol.OutcomeAssessRequest {
	return protocol.OutcomeAssessRequest{
		Scope: scope, TargetKind: kind, TargetID: id, Key: key, ExecutionID: "run",
		Result: "success", ObservedAt: "2026-11-01T00:00:00Z", Utility: "unknown", UtilityEvidenceIDs: []string{},
		Verification: protocol.Verification{Kind: "agent_assertion", Assessor: "host", CheckDescription: "Launch moved executable", EvidenceIDs: []string{}},
	}
}

func TestEraseEpisodeRedactsOnlyItsScopedAttemptGroups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "erase-correlations.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	start := experienceFixture()
	ep, err := db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	try := protocol.AttemptRecordRequest{Scope: start.Scope, Key: "try", ExperienceID: ep.ID, Approach: "Test installation", EvidenceIDs: []string{}}
	attempt, err := db.RecordAttempt(try)
	if err != nil {
		t.Fatal(err)
	}
	makeEvidence := func(scope, key, group string) (protocol.EvidenceRecordRequest, string) {
		t.Helper()
		r := protocol.EvidenceRecordRequest{Scope: scope, Key: key, Text: "Observed a later result", Source: "Local runner", Origin: "tool_result", ObservedAt: start.StartedAt, EvidenceGroupID: group}
		saved, err := db.RecordEvidence(r)
		if err != nil {
			t.Fatal(err)
		}
		return r, saved.ID
	}
	local, localID := makeEvidence(start.Scope, "local", attempt.ID)
	foreign, foreignID := makeEvidence("project:B", "foreign", attempt.ID)
	unrelated, unrelatedID := makeEvidence(start.Scope, "independent", "external-group")
	check := func(req protocol.EvidenceRecordRequest, id string, group any) {
		t.Helper()
		sources, partial, err := db.bundleEvidence(req.Scope, []string{id})
		if err != nil || partial || len(sources) != 1 {
			t.Fatalf("missing original %s: %v", id, err)
		}
		var fields map[string]any
		if err := json.Unmarshal(sources[0], &fields); err != nil || fields["evidence_group_id"] != group || fields["text"] != req.Text || fields["source"] != req.Source {
			t.Fatalf("%s projection after erase: %s, err=%v", req.Scope, sources[0], err)
		}
		if got, err := db.RecordEvidence(req); err != nil || got.ID != id || !got.Replayed {
			t.Fatalf("evidence receipt: %+v, %v", got, err)
		}
	}
	check(local, localID, attempt.ID)
	erase := protocol.MemoryWriteRequest{Scope: start.Scope, Key: "erase", ID: ep.ID}
	if got, err := db.Delete(erase); err != nil || got.Replayed {
		t.Fatalf("erase: %+v, %v", got, err)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	if got, err := db.Delete(erase); err != nil || !got.Replayed || got.ID != ep.ID {
		t.Fatalf("erase replay: %+v, %v", got, err)
	}
	check(local, localID, nil)
	check(foreign, foreignID, attempt.ID)
	check(unrelated, unrelatedID, "external-group")
	_, err = db.RecordAttempt(try)
	requireCode(t, err, "RESOURCE_DELETED")
}

func TestEpisodeHistoryRetractsVerificationAndCascades(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.lbug")
	db := openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	start := experienceFixture()
	episode, err := db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	source := protocol.EvidenceRecordRequest{
		Scope: start.Scope, Key: "evidence", Text: "Loader check passed", Source: "loader.log", Origin: "tool_result",
		ObservedAt: start.StartedAt, EvidenceGroupID: "incident",
		CheckReceipt: &protocol.CheckReceipt{ExecutionID: "run", CheckDescription: "Launch moved executable", ArtifactRef: "file:loader.log"},
	}
	ev, err := db.RecordEvidence(source)
	if err != nil {
		t.Fatal(err)
	}
	try := protocol.AttemptRecordRequest{Scope: start.Scope, Key: "try", ExperienceID: episode.ID, Approach: "Relocate package", EvidenceIDs: []string{ev.ID}}
	attempt, err := db.RecordAttempt(try)
	if err != nil {
		t.Fatal(err)
	}
	req := historyAssessment(start.Scope, "attempt", attempt.ID, "first")
	first, err := db.AssessOutcome(req)
	if err != nil {
		t.Fatal(err)
	}
	fix := req
	fix.Key = "fix"
	fix.SupersedesAssessmentID = &first.ID
	fix.Verification.Kind = "deterministic_check"
	fix.Verification.EvidenceIDs = []string{ev.ID}
	corrected, err := db.AssessOutcome(fix)
	if err != nil {
		t.Fatal(err)
	}
	summary := historyAssessment(start.Scope, "experience", episode.ID, "task")
	summary.Result = "partial"
	if _, err := db.AssessOutcome(summary); err != nil {
		t.Fatal(err)
	}

	read := func() protocol.ExperienceReadResult {
		t.Helper()
		page, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: start.Scope, ID: episode.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Assessments) != 3 || len(page.Attempts) != 1 || page.Truncated {
			t.Fatalf("incorrect history counts: %d/%d, truncated=%v", len(page.Assessments), len(page.Attempts), page.Truncated)
		}
		return page
	}
	checkProof := func(want bool) protocol.ExperienceReadResult {
		t.Helper()
		page := read()
		var head, old protocol.OutcomeReadRecord
		for _, raw := range page.Assessments {
			var item protocol.OutcomeReadRecord
			if err := json.Unmarshal(raw, &item); err != nil {
				t.Fatal(err)
			}
			switch item.ID {
			case first.ID:
				old = item
			case corrected.ID:
				head = item
			}
		}
		if old.ID != first.ID || old.Effective || old.IndependentlyVerified || !head.Effective || head.IndependentlyVerified != want {
			t.Fatalf("old=%+v, head=%+v", old, head)
		}
		return page
	}
	if page := checkProof(true); !slices.Equal(page.EvidenceIDs, []string{ev.ID}) {
		t.Fatalf("incomplete evidence union: %v", page.EvidenceIDs)
	}
	if _, err := db.Invalidate(protocol.InvalidateRequest{MemoryWriteRequest: protocol.MemoryWriteRequest{ID: ev.ID, Scope: start.Scope, Key: "invalidate"}, Reason: "Mismeasured", Source: "operator"}); err != nil {
		t.Fatal(err)
	}
	checkProof(false)
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: start.Scope, ID: ev.ID, Key: "delete-check"}); err != nil {
		t.Fatal(err)
	}
	page := checkProof(false)
	wire, err := json.Marshal(page)
	if err != nil || bytes.Contains(wire, []byte(ev.ID)) {
		t.Fatalf("deleted verification ID in history: %s, err %v", wire, err)
	}
	if _, err := db.Delete(protocol.MemoryWriteRequest{Scope: start.Scope, ID: episode.ID, Key: "delete-task"}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = openTestStoreWithMaxDBSize(t, path, raceSafeMaxDBSize)
	for _, table := range []string{"LearningAttempt", "LearningOutcome", "LearningExperience"} {
		requireSpikeRows(t, db, "MATCH (n:"+table+") RETURN count(n);", nil, []any{int64(0)})
	}
	_, err = db.RecordAttempt(try)
	requireCode(t, err, "RESOURCE_DELETED")
	for _, r := range []protocol.OutcomeAssessRequest{req, fix, summary} {
		_, err := db.AssessOutcome(r)
		requireCode(t, err, "RESOURCE_DELETED")
	}
}

func TestEpisodeHistoryTruncatesWholeRowsAfterCheckingSuccessors(t *testing.T) {
	db := openTestStoreWithMaxDBSize(t, filepath.Join(t.TempDir(), "budget.lbug"), raceSafeMaxDBSize)
	start := experienceFixture()
	ep, err := db.StartExperience(start)
	if err != nil {
		t.Fatal(err)
	}
	r := historyAssessment(start.Scope, "experience", ep.ID, "first")
	first, err := db.AssessOutcome(r)
	if err != nil {
		t.Fatal(err)
	}
	large := r
	large.Verification.CheckDescription = strings.Repeat("<", 7900)
	for i := range 24 {
		large.Key = fmt.Sprintf("run-%02d", i)
		large.ExecutionID = large.Key
		if _, err := db.AssessOutcome(large); err != nil {
			t.Fatal(err)
		}
	}
	r.Key = "correction"
	r.SupersedesAssessmentID = &first.ID
	if _, err := db.AssessOutcome(r); err != nil {
		t.Fatal(err)
	}
	page, err := db.ReadExperience(protocol.ExperienceReadRequest{Scope: start.Scope, ID: ep.ID})
	if err != nil {
		t.Fatal(err)
	}
	var wire bytes.Buffer
	if err := protocol.Encode(&wire, page, nil); err != nil {
		t.Fatal(err)
	}
	if !page.Truncated || len(page.Assessments) < 17 || len(page.Assessments) >= 26 || wire.Len() > protocol.MaxLearningResponseBytes || wire.Len() < protocol.MaxLearningResponseBytes-50000 {
		t.Fatalf("truncation: %d bytes, %d assessments, truncated=%t", wire.Len(), len(page.Assessments), page.Truncated)
	}
	var original protocol.OutcomeReadRecord
	if err := json.Unmarshal(page.Assessments[0], &original); err != nil {
		t.Fatal(err)
	}
	if original.ID != first.ID || original.Effective {
		t.Fatalf("omitted correction left wrong head: %+v", original)
	}
}

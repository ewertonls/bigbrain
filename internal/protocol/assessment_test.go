package protocol

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func outcomeFixture() OutcomeAssessRequest {
	return OutcomeAssessRequest{
		Scope: "project:orbit", Key: "assess", TargetKind: "attempt", TargetID: "attempt-1", ExecutionID: "run-1",
		Result: "success", Verification: Verification{Kind: "deterministic_check", Assessor: "runner",
			CheckDescription: "Launched after relocation", EvidenceIDs: []string{"e2", "e1"}},
		ObservedAt: "2026-11-01T07:00:00.1230-03:00", Utility: "unknown", UtilityEvidenceIDs: []string{"u2", "u1"},
	}
}

func TestAssessmentContractsRoundTripDesignRecords(t *testing.T) {
	data, err := os.ReadFile("../../docs/intelligence/contracts/examples/relocatable-package.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []map[string]any
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, original := range fixtures {
		kind := original["kind"].(string)
		if kind != "attempt" && kind != "outcome" {
			continue
		}
		count[kind]++
		id := original["id"].(string)
		request := make(map[string]any, len(original))
		for k, v := range original {
			switch k {
			case "kind", "contract_version", "id":
			default:
				request[k] = v
			}
		}
		request["key"] = "retry"
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var record any
		switch kind {
		case "attempt":
			var input AttemptRecordRequest
			if err := DecodeLearningRequest(bytes.NewReader(body), &input); err != nil {
				t.Fatal(err)
			}
			canonical, err := input.Canonical()
			if err != nil {
				t.Fatal(err)
			}
			record = canonical.Record(id)
		case "outcome":
			var input OutcomeAssessRequest
			if err := DecodeLearningRequest(bytes.NewReader(body), &input); err != nil {
				t.Fatal(err)
			}
			canonical, err := input.Canonical()
			if err != nil {
				t.Fatal(err)
			}
			record = canonical.Record(id)
		}
		want, err := CanonicalLearningJSON(original)
		if err != nil {
			t.Fatal(err)
		}
		got, err := CanonicalLearningJSON(record)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("record %s: got %s, error %v; want %s", id, got, err, want)
		}
	}
	if count["attempt"] != 2 || count["outcome"] != 2 {
		t.Fatalf("unexpected fixture counts: %v", count)
	}
}

func TestAssessmentResultAndVerificationAreIndependent(t *testing.T) {
	for _, result := range []string{"success", "failure", "partial", "unknown", "blocked"} {
		for _, kind := range []string{"deterministic_check", "user_attestation", "agent_assertion"} {
			request := outcomeFixture()
			request.Result = result
			request.Verification.Kind = kind
			canonical, err := request.Canonical()
			if err != nil || canonical.Result != result || canonical.Verification.Kind != kind || canonical.Utility != "unknown" {
				t.Fatalf("lost result or attribution: %+v, %v", canonical, err)
			}
			request.Verification.EvidenceIDs = []string{}
			err = request.Validate()
			needsEvidence := kind != "agent_assertion" && result != "unknown" && result != "blocked"
			if (err != nil) != needsEvidence {
				t.Errorf("%s/%s without verification evidence: %v", kind, result, err)
			}
		}
	}
	request := outcomeFixture()
	request.SupersedesAssessmentID = new("prior")
	canonical, err := request.Canonical()
	if err != nil || canonical.ObservedAt != "2026-11-01T10:00:00.123Z" ||
		!slices.Equal(canonical.Verification.EvidenceIDs, []string{"e1", "e2"}) || !slices.Equal(canonical.UtilityEvidenceIDs, []string{"u1", "u2"}) ||
		!slices.Equal(request.Verification.EvidenceIDs, []string{"e2", "e1"}) || !slices.Equal(request.UtilityEvidenceIDs, []string{"u2", "u1"}) {
		t.Fatalf("canonical outcome: %+v, %v", canonical, err)
	}
	persisted := canonical.Record("assessment")
	read := OutcomeReadRecord{OutcomeRecord: persisted, Effective: true, IndependentlyVerified: false}
	body, err := json.Marshal(read)
	if err != nil {
		t.Fatal(err)
	}
	var projected map[string]any
	if err := json.Unmarshal(body, &projected); err != nil {
		t.Fatal(err)
	}
	if projected["effective"] != true || projected["independently_verified"] != false || projected["supersedes_assessment_id"] != "prior" {
		t.Fatalf("read flags or predecessor missing: %s", body)
	}
	if _, err := CanonicalLearningJSON(persisted); err != nil {
		t.Fatal(err)
	}
	requestBody, err := json.Marshal(canonical)
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.Unmarshal(requestBody, &input); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"effective", "independently_verified", "effective_utility"} {
		input[k] = true
		b, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeLearningRequest(bytes.NewReader(b), new(OutcomeAssessRequest)); err == nil {
			t.Fatalf("write accepted %s", k)
		}
		delete(input, k)
	}
}

func TestApplicationOutcomeUtilityHasSeparateAttribution(t *testing.T) {
	r := outcomeFixture()
	r.TargetKind, r.TargetID = "application", "stable-application"
	r.UtilityEvidenceIDs = []string{}
	if err := r.Validate(); err != nil {
		t.Fatalf("unknown utility on a successful execution: %v", err)
	}
	for _, utility := range []string{"helpful", "harmful", "neutral"} {
		r.Utility = utility
		r.UtilityAssessor = new("Operator who evaluated the applied check")
		r.UtilityRationale = new("Compared the work required with and without the check.")
		r.UtilityEvidenceIDs = []string{"u2", "u1"}
		canonical, err := r.Canonical()
		if err != nil || canonical.Utility != utility || canonical.Result != "success" ||
			!slices.Equal(canonical.UtilityEvidenceIDs, []string{"u1", "u2"}) || !slices.Equal(canonical.Verification.EvidenceIDs, []string{"e1", "e2"}) {
			t.Fatalf("independent %s assessment: %+v, %v", utility, canonical, err)
		}
		for _, edit := range []func(*OutcomeAssessRequest){
			func(r *OutcomeAssessRequest) { r.UtilityAssessor = nil },
			func(r *OutcomeAssessRequest) { r.UtilityRationale = nil },
			func(r *OutcomeAssessRequest) { r.UtilityEvidenceIDs = []string{} },
			func(r *OutcomeAssessRequest) { r.TargetKind = "experience" },
			func(r *OutcomeAssessRequest) { r.Utility = "probably_helpful" },
		} {
			bad := canonical
			edit(&bad)
			if err := bad.Validate(); err == nil {
				t.Fatalf("accepted unattributed or invalid utility: %+v", bad)
			}
		}
	}
}

func TestOutcomeAdmissionRejectsInvalidIdentityAndAttribution(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*OutcomeAssessRequest)
	}{
		{"wrong scope", func(r *OutcomeAssessRequest) { r.Scope = "global" }},
		{"missing key", func(r *OutcomeAssessRequest) { r.Key = "" }},
		{"unsupported target", func(r *OutcomeAssessRequest) { r.TargetKind = "proposal" }},
		{"missing target", func(r *OutcomeAssessRequest) { r.TargetID = "" }},
		{"missing execution", func(r *OutcomeAssessRequest) { r.ExecutionID = " " }},
		{"bad predecessor", func(r *OutcomeAssessRequest) { r.SupersedesAssessmentID = new(" ") }},
		{"result from confidence", func(r *OutcomeAssessRequest) { r.Result = "probably_ok" }},
		{"unrecognized verifier", func(r *OutcomeAssessRequest) { r.Verification.Kind = "group_vote" }},
		{"no assessor", func(r *OutcomeAssessRequest) { r.Verification.Assessor = "" }},
		{"no check", func(r *OutcomeAssessRequest) { r.Verification.CheckDescription = " " }},
		{"duplicate checks", func(r *OutcomeAssessRequest) { r.Verification.EvidenceIDs = []string{"repeat", "repeat"} }},
		{"invalid time", func(r *OutcomeAssessRequest) { r.ObservedAt = "eventually" }},
		{"nonapplication utility", func(r *OutcomeAssessRequest) { r.Utility = "helpful" }},
		{"blank utility attribution", func(r *OutcomeAssessRequest) { r.UtilityAssessor = new(" ") }},
		{"long utility rationale", func(r *OutcomeAssessRequest) { r.UtilityRationale = new(strings.Repeat("é", 4001)) }},
		{"duplicate utility evidence", func(r *OutcomeAssessRequest) { r.UtilityEvidenceIDs = []string{"repeat", "repeat"} }},
		{"missing utility evidence list", func(r *OutcomeAssessRequest) { r.UtilityEvidenceIDs = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := outcomeFixture()
			tc.edit(&r)
			if err := r.Validate(); err == nil {
				t.Fatalf("accepted %+v", r)
			}
		})
	}
}

func TestAttemptAdmissionAndPredecessor(t *testing.T) {
	request := AttemptRecordRequest{Scope: "project:A", Key: "retry", ExperienceID: "episode", Approach: "Try a different package", EvidenceIDs: []string{"b", "a"}, PreviousAttemptID: new("failed-attempt")}
	canonical, err := request.Canonical()
	if err != nil || !slices.Equal(canonical.EvidenceIDs, []string{"a", "b"}) || !slices.Equal(request.EvidenceIDs, []string{"b", "a"}) || !reflect.DeepEqual(canonical.PreviousAttemptID, request.PreviousAttemptID) {
		t.Fatalf("canonical attempt %+v, %v", canonical, err)
	}
	for _, edit := range []func(*AttemptRecordRequest){
		func(r *AttemptRecordRequest) { r.PreviousAttemptID = new("") },
		func(r *AttemptRecordRequest) { r.Scope = "global" },
		func(r *AttemptRecordRequest) { r.Key = "" },
		func(r *AttemptRecordRequest) { r.ExperienceID = "" },
		func(r *AttemptRecordRequest) { r.Approach = strings.Repeat("X", 8001) },
		func(r *AttemptRecordRequest) { r.EvidenceIDs = []string{"a", "a"} },
	} {
		r := request
		edit(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("accepted invalid attempt %+v", r)
		}
	}
}

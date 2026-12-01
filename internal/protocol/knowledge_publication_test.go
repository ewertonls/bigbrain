package protocol

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func publicFieldsFixture() PublicKnowledgeFields {
	return PublicKnowledgeFields{KnowledgeKind: "warning", Statement: "Check the installed program.",
		AppliesWhen: Condition{All: []Condition{{Field: "build.linkage", Op: "eq", Value: "dynamic-native"},
			{Field: "library.version", Op: "version_gte", Scheme: "semver", Value: "1.2.3"}}},
		ExcludedWhen:       []Condition{{Field: "target.os", Op: "eq", Value: "windows"}},
		VerificationRecipe: []string{"Move the release.", "Launch its executable."}, ApprovedSource: "Public packaging report",
		Review: ReviewAttribution{Reviewer: "public-review", PolicyVersion: "release-v1", ReviewedAt: "2026-11-01T07:00:00-03:00"}}
}

func TestKnowledgePublicationCanonicalizesReviewedProjection(t *testing.T) {
	write := KnowledgePublishRequest{Scope: "project:origin", Key: "public-copy", KnowledgeID: "family", ExpectedRevision: 2,
		SourceSnapshot: strings.Repeat("a", 64), PublicFields: publicFieldsFixture()}
	preview, err := write.PreviewRequest().Canonical()
	if err != nil {
		t.Fatal(err)
	}
	approved, err := write.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	want, err := CanonicalLearningJSON(preview.PublicFields)
	if err != nil {
		t.Fatal(err)
	}
	got, err := CanonicalLearningJSON(approved.PublicFields)
	if err != nil || !bytes.Equal(got, want) || approved.PublicFields.Review.ReviewedAt != "2026-11-01T10:00:00Z" {
		t.Fatalf("approved projection changed: %s vs %s, %v", got, want, err)
	}
	f := approved.PublicFields
	for _, tc := range []struct {
		context TaskContext
		want    ConditionState
	}{
		{TaskContext{"build.linkage": "dynamic-native", "library.version": "2.0.0", "target.os": "linux"}, ConditionMatch},
		{TaskContext{"build.linkage": "dynamic-native", "library.version": "2.0.0"}, ConditionUnknown},
		{TaskContext{"build.linkage": "dynamic-native", "library.version": "2.0.0", "target.os": "windows"}, ConditionMismatch},
	} {
		res, err := EvaluateConditions(f.AppliesWhen, f.ExcludedWhen, tc.context)
		if err != nil || res.State != tc.want {
			t.Fatalf("public condition %v: %+v, %v", tc.context, res, err)
		}
	}
	for _, edit := range []func(*KnowledgePublishRequest){
		func(r *KnowledgePublishRequest) { r.Scope = "global" },
		func(r *KnowledgePublishRequest) { r.ExpectedRevision = 0 },
		func(r *KnowledgePublishRequest) { r.Key = "" },
		func(r *KnowledgePublishRequest) { r.SourceSnapshot = "unreviewed" },
		func(r *KnowledgePublishRequest) { r.PublicFields.KnowledgeKind = "preference" },
		func(r *KnowledgePublishRequest) { r.PublicFields.ApprovedSource = " " },
		func(r *KnowledgePublishRequest) { r.PublicFields.Review.Reviewer = "" },
		func(r *KnowledgePublishRequest) { r.PublicFields.VerificationRecipe = []string{} },
		func(r *KnowledgePublishRequest) { r.PublicFields.ExcludedWhen = nil },
		func(r *KnowledgePublishRequest) {
			r.PublicFields.AppliesWhen = Condition{Field: "unknown", Op: "eq", Value: true}
		},
		func(r *KnowledgePublishRequest) { r.PublicFields.Statement = string([]byte{0xff}) },
		func(r *KnowledgePublishRequest) {
			step := strings.Repeat("界", 8000)
			r.PublicFields.VerificationRecipe = []string{step, step, step}
		},
	} {
		r := write
		edit(&r)
		if err := r.Validate(); err == nil {
			t.Error("accepted invalid publication")
		}
	}
}

func TestPublicProjectionWireAllowlist(t *testing.T) {
	request := KnowledgePublicationPreviewRequest{Scope: "project:A", KnowledgeID: "family", ExpectedRevision: 4, PublicFields: publicFieldsFixture()}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := DecodeLearningRequest(bytes.NewReader(body), new(KnowledgePublicationPreviewRequest)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		level string
		field string
		omit  bool
	}{
		{"request", "key", false}, {"request", "approve", false}, {"request", "source_snapshot", false},
		{"public_fields", "supporting_evidence_ids", false}, {"public_fields", "contrary_evidence_ids", false},
		{"public_fields", "revert_revision", false}, {"public_fields", "scope", false}, {"public_fields", "experience_id", false},
		{"public_fields", "excluded_when", true}, {"public_fields", "approved_source", true}, {"public_fields", "review", true},
		{"review", "allowed_scope", false}, {"review", "reviewer_origin", false}, {"review", "policy_version", true},
	} {
		var request map[string]any
		if err := json.Unmarshal(body, &request); err != nil {
			t.Fatal(err)
		}
		object := request
		if tc.level != "request" {
			object = request["public_fields"].(map[string]any)
		}
		if tc.level == "review" {
			object = object["review"].(map[string]any)
		}
		if tc.omit {
			delete(object, tc.field)
		} else {
			object[tc.field] = "private"
		}
		raw, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeLearningRequest(bytes.NewReader(raw), new(KnowledgePublicationPreviewRequest)); err == nil {
			t.Errorf("accepted malformed %s.%s", tc.level, tc.field)
		}
	}
}

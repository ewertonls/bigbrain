package store

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAssistedGrantRequiresConfiguredScopeKindAndVersion(t *testing.T) {
	s := Store{reviewPolicyPath: filepath.Join(t.TempDir(), "review-policy.json")}
	const row = `{"scope":"project:A","reviewer":"operator","reviewer_origin":"human","knowledge_kinds":["warning","lesson"]}`
	const policy = `{"policy_version":"standing-v1","grants":[` + row + `]}`
	read := func() (reviewGrant, error) { return s.assistedGrant("project:A", "operator", "standing-v1", "warning") }
	_, err := read()
	requireCode(t, err, "REVIEW_REQUIRED")
	storePolicy := func(data string) {
		t.Helper()
		if err := os.WriteFile(s.reviewPolicyPath, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	storePolicy(policy)
	grant, err := read()
	if err != nil || grant.ReviewerOrigin != "human" || grant.Scope != "project:A" || !slices.Equal(grant.KnowledgeKinds, []string{"lesson", "warning"}) {
		t.Fatalf("unexpected standing grant: %+v, %v", grant, err)
	}
	for _, altered := range []string{
		strings.ReplaceAll(policy, "project:A", "project:B"), strings.ReplaceAll(policy, "operator", "other"),
		strings.ReplaceAll(policy, "standing-v1", "prior-version"), strings.ReplaceAll(policy, `"warning",`, ""),
		strings.ReplaceAll(policy, "human", "unattended"), strings.ReplaceAll(policy, row, row+","+row),
		strings.ReplaceAll(policy, `"grants":`, `"grants":null,"grants":`), `{}`, `{"policy_version":"standing-v1","grants":[]}`,
	} {
		storePolicy(altered)
		_, err := read()
		requireCode(t, err, "REVIEW_REQUIRED")
	}
	storePolicy(policy)
	if err := os.Chmod(s.reviewPolicyPath, 0660); err != nil {
		t.Fatal(err)
	}
	_, err = read()
	requireCode(t, err, "REVIEW_REQUIRED")
	link := s.reviewPolicyPath + ".link"
	if err := os.Chmod(s.reviewPolicyPath, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(s.reviewPolicyPath, link); err != nil {
		t.Fatal(err)
	}
	s.reviewPolicyPath = link
	_, err = read()
	requireCode(t, err, "REVIEW_REQUIRED")
}

func TestPublicationGrantIsSeparateFromLocalQualification(t *testing.T) {
	dir := t.TempDir()
	s := Store{reviewPolicyPath: filepath.Join(dir, "review-policy.json")}
	if err := os.WriteFile(s.reviewPolicyPath, []byte(qualificationPolicy), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := s.publicationGrant("project:A", "operator", "assisted-v1", "warning")
	requireCode(t, err, "REVIEW_REQUIRED")
	path := filepath.Join(dir, "publication-policy.json")
	public := strings.ReplaceAll(qualificationPolicy, "assisted-v1", "release-v1")
	if err := os.WriteFile(path, []byte(public), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = s.publicationGrant("project:A", "operator", "assisted-v1", "warning")
	requireCode(t, err, "REVIEW_REQUIRED")
	grant, err := s.publicationGrant("project:A", "operator", "release-v1", "warning")
	if err != nil || grant.Scope != "project:A" || grant.Reviewer != "operator" {
		t.Fatalf("publication grant: %+v, %v", grant, err)
	}
	_, err = s.assistedGrant("project:A", "operator", "release-v1", "warning")
	requireCode(t, err, "REVIEW_REQUIRED")
}

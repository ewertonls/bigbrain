package store

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

type reviewGrant struct {
	Scope          string   `json:"scope"`
	Reviewer       string   `json:"reviewer"`
	ReviewerOrigin string   `json:"reviewer_origin"`
	KnowledgeKinds []string `json:"knowledge_kinds"`
}

// The OS account controlling the database owns this file. The request names
// an existing grant for attribution; it cannot assign itself scope or kinds.
func (s *Store) assistedGrant(scope, reviewer, version, kind string) (reviewGrant, error) {
	return configuredReviewGrant(s.reviewPolicyPath, scope, reviewer, version, kind, true)
}

func (s *Store) publicationGrant(scope, reviewer, version, kind string) (reviewGrant, error) {
	path := filepath.Join(filepath.Dir(s.reviewPolicyPath), "publication-policy.json")
	return configuredReviewGrant(path, scope, reviewer, version, kind, false)
}

func configuredReviewGrant(path, scope, reviewer, version, kind string, allowProcedure bool) (reviewGrant, error) {
	var none reviewGrant
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return none, protocol.NewError("REVIEW_REQUIRED", "Configure a standing grant in the selected database's "+filepath.Base(path)+".")
	}
	defer file.Close()
	var policy struct {
		Version string        `json:"policy_version"`
		Grants  []reviewGrant `json:"grants"`
	}
	invalid := protocol.NewError("REVIEW_REQUIRED", "Correct the selected database's "+filepath.Base(path)+" before reviewing knowledge.")
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&022 != 0 {
		return none, invalid
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Geteuid()) || protocol.DecodeLearningRequest(file, &policy) != nil ||
		policy.Grants == nil || strings.TrimSpace(policy.Version) == "" || len(policy.Version) > 256 {
		return none, invalid
	}
	var selected *reviewGrant
	for i := range policy.Grants {
		g := &policy.Grants[i]
		project, ok := strings.CutPrefix(g.Scope, "project:")
		if !ok || !protocol.ValidProjectID(project) || strings.TrimSpace(g.Reviewer) == "" || len(g.Reviewer) > 256 ||
			(g.ReviewerOrigin != "human" && g.ReviewerOrigin != "authorized_agent") || len(g.KnowledgeKinds) == 0 {
			return none, invalid
		}
		slices.Sort(g.KnowledgeKinds)
		for j, k := range g.KnowledgeKinds {
			if (k != "lesson" && k != "warning" && !(allowProcedure && k == "procedure")) || (j > 0 && k == g.KnowledgeKinds[j-1]) {
				return none, invalid
			}
		}
		if g.Scope == scope && g.Reviewer == reviewer && slices.Contains(g.KnowledgeKinds, kind) {
			if selected != nil {
				return none, invalid
			}
			selected = g
		}
	}
	if selected == nil || version != policy.Version {
		return none, protocol.NewError("REVIEW_REQUIRED", "The configured policy does not grant this project, reviewer, kind and version.")
	}
	return *selected, nil
}

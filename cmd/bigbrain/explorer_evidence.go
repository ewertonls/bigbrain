package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

type explorerEvidenceResult struct {
	protocol.EvidenceReadResult
	ArtifactStatus string `json:"artifact_status"`
}

func (v *viewer) learningEvidence(ctx context.Context, q protocol.ExperienceReadRequest) (explorerEvidenceResult, error) {
	e, err := readVisible[protocol.EvidenceReadResult](ctx, v, q.Scope, "evidence-read-v1", q)
	if err != nil {
		return explorerEvidenceResult{}, err
	}
	status := "uninspected"
	if e.CheckReceipt != nil {
		status = localArtifactStatus(v.binding.Workspace, e.CheckReceipt.ArtifactRef)
	}
	return explorerEvidenceResult{e, status}, nil
}

// Inspect only a regular file named by the stored receipt inside the bound
// workspace. A file's presence today cannot re-verify its historical contents.
func localArtifactStatus(workspace, ref string) string {
	if filepath.IsAbs(ref) {
		var err error
		ref, err = filepath.Rel(workspace, ref)
		if err != nil {
			return "uninspected"
		}
	}
	if !filepath.IsLocal(ref) || ref == "." || strings.Contains(ref, ":") {
		return "uninspected"
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "uninspected"
	}
	defer root.Close()
	info, err := root.Stat(ref)
	if errors.Is(err, fs.ErrNotExist) {
		return "missing"
	}
	if err != nil || !info.Mode().IsRegular() {
		return "uninspected"
	}
	return "present"
}

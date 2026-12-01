package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestSkillDraftRetainsReviewedContentOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	definition := protocol.Procedure{
		Parameters:    []protocol.ProcedureParameter{{Name: "file", Type: "string", Description: "Reviewed file path."}},
		Steps:         []protocol.ProcedureStep{{Action: "Inspect {{file}}.\r---\n# embedded heading", ExpectedObservation: "Compare the byte count.", StopWhen: "Stop on mismatch.", OnFailure: "Rebuild {{file}}."}},
		SourceExample: "The approved public package had one file.", ExitChecks: []string{"Confirm a complete match."}}
	revision := protocol.KnowledgeRevision{ContractVersion: 1, Kind: "knowledge_revision", Scope: "global", KnowledgeID: "public-family", Revision: 1, KnowledgeKind: "procedure", Lifecycle: "qualified", Procedure: &definition,
		Statement: "Inspect the released package.", AppliesWhen: protocol.Condition{Field: "target.os", Op: "eq", Value: "linux"}, ExcludedWhen: []protocol.Condition{{Field: "native_library.available", Op: "eq", Value: false}},
		VerificationRecipe: []string{"Confirm {{file}} matches the manifest."}, ApprovedSource: "Public report 17", Review: protocol.ReviewAttribution{Reviewer: "Public reviewer", PolicyVersion: "2", ReviewedAt: "2026-12-01T01:00:00Z"}}
	var first []byte
	for _, target := range []string{"private-A", "private-B"} {
		if err := os.Mkdir(target, 0700); err != nil {
			t.Fatal(err)
		}
		dir, err := openSkillDirectory(target)
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		bindings := protocol.ProcedureBindings{"file": "do-not-render-" + target}
		req := protocol.SkillDraftRequest{Scope: "project:" + target, Visibility: "portable", KnowledgeID: revision.KnowledgeID, Revision: 1, Task: protocol.ProcedureAdviceRequest{ProcedureParameters: &bindings}}
		results := &protocol.TransferResults{Scope: req.Scope, State: "observed", Applications: 7}
		if target == "private-B" {
			results.Applications = 9
		}
		draft := protocol.SkillDraftResult{Disposition: "recommended", Reasons: []string{}, Revision: &revision, Results: results}
		receipt, err := exportSkillDraft(dir, req, draft)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(target, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data)
		if receipt.Path != filepath.Join(target, "SKILL.md") || receipt.SHA256 != hex.EncodeToString(digest[:]) || receipt.Results != results {
			t.Fatalf("invalid receipt: %+v", receipt)
		}
		bad := []string{"private-A", "private-B", "do-not-render", "observed", "\n# embedded heading", "\n---\n# embedded"}
		for _, s := range bad {
			if bytes.Contains(data, []byte(s)) {
				t.Fatalf("unexpected content %q in draft", s)
			}
		}
		for _, s := range []string{"name: bigbrain-procedure-draft", revision.Statement, revision.ApprovedSource, "Public reviewer", "global", "public-family", "Revision\n\n    1", "{{file}} (string)", definition.Parameters[0].Description, "Step 1", "    # embedded heading", definition.Steps[0].StopWhen, definition.Steps[0].ExpectedObservation, definition.Steps[0].OnFailure, definition.SourceExample, definition.ExitChecks[0], revision.VerificationRecipe[0], `"field": "target.os"`, `"field": "native_library.available"`, revision.Review.ReviewedAt} {
			if !bytes.Contains(data, []byte(s)) {
				t.Errorf("missing reviewed field %q", s)
			}
		}
		if first != nil && !bytes.Equal(first, data) {
			t.Fatal("target-local fields entered portable bytes")
		}
		first = data
	}
}

func TestSkillDraftWithholdsIneligibleOrMismatchedContent(t *testing.T) {
	t.Chdir(t.TempDir())
	dir, err := openSkillDirectory(".")
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	req := protocol.SkillDraftRequest{Scope: "project:viewer", KnowledgeID: "family", Revision: 1, Visibility: "portable"}
	for _, disposition := range []string{"conditional", "withheld"} {
		draft := protocol.SkillDraftResult{Disposition: disposition, Reasons: []string{"CONTEXT_MISSING"}, MissingFields: []string{"target.os"}}
		receipt, err := exportSkillDraft(dir, req, draft)
		if err != nil || receipt.Disposition != disposition || receipt.Path != "" || !slices.Equal(receipt.MissingFields, draft.MissingFields) || !slices.Equal(receipt.Reasons, draft.Reasons) {
			t.Fatalf("%s: %+v, %v", disposition, receipt, err)
		}
	}
	for _, result := range []protocol.SkillDraftResult{
		{Disposition: "conditional", Revision: &protocol.KnowledgeRevision{Scope: "global"}},
		{Disposition: "recommended", Revision: &protocol.KnowledgeRevision{Scope: req.Scope, Revision: req.Revision, KnowledgeID: req.KnowledgeID}},
		{Disposition: "recommended", Results: &protocol.TransferResults{Scope: "project:elsewhere"}},
		{Disposition: "unknown"},
	} {
		if _, err := exportSkillDraft(dir, req, result); err == nil {
			t.Fatalf("accepted malformed result: %+v", result)
		}
	}
	names, err := os.ReadDir(".")
	if err != nil || len(names) != 0 {
		t.Fatalf("refused exports left files: %v, %v", names, err)
	}
}

func TestSkillDraftWritesInPinnedDirectoryWithoutReplacingFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, dir := range []string{"chosen", "other"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("other", "alias"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"alias", "alias/subdir", "chosen/../other", "absent", ""} {
		if dir, err := openSkillDirectory(path); err == nil {
			dir.Close()
			t.Fatalf("accepted %q", path)
		}
	}
	dir, err := openSkillDirectory("chosen")
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := os.Rename("chosen", "pinned"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", "chosen"); err != nil {
		t.Fatal(err)
	}

	content := bytes.Repeat([]byte("artifact\n"), 4096)
	const callers = 12
	results := make(chan error, callers)
	var writers sync.WaitGroup
	for range callers {
		writers.Go(func() { results <- writeSkillFile(dir, content) })
	}
	writers.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
			continue
		}
		var problem *protocol.Error
		if !errors.As(err, &problem) || problem.Code != "OUTPUT_EXISTS" {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir("pinned")
	if err != nil || len(entries) != 1 || entries[0].Name() != "SKILL.md" || wins != 1 {
		t.Fatalf("pinned directory: winners %d files %v, %v", wins, entries, err)
	}
	got, err := os.ReadFile("pinned/SKILL.md")
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("incomplete draft, size %d, %v", len(got), err)
	}
	info, err := os.Stat("pinned/SKILL.md")
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("draft permissions: %v, %v", info, err)
	}
	if entries, err := os.ReadDir("other"); err != nil || len(entries) != 0 {
		t.Fatalf("followed substituted directory: %v, %v", entries, err)
	}

	if err := os.WriteFile("sentinel", []byte("prior data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../sentinel", "other/SKILL.md"); err != nil {
		t.Fatal(err)
	}
	other, err := openSkillDirectory("other")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := writeSkillFile(other, content); err == nil {
		t.Fatal("wrote through existing file symlink")
	}
	saved, err := os.ReadFile("sentinel")
	if err != nil || string(saved) != "prior data" {
		t.Fatalf("changed symlink target: %q %v", saved, err)
	}
}

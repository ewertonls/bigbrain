package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
	"golang.org/x/sys/unix"
)

type skillExportReceipt struct {
	Visibility    string                    `json:"visibility"`
	KnowledgeID   string                    `json:"knowledge_id"`
	Revision      int64                     `json:"revision"`
	Disposition   string                    `json:"disposition"`
	Reasons       []string                  `json:"reasons"`
	MissingFields []string                  `json:"missing_fields,omitempty"`
	Results       *protocol.TransferResults `json:"results,omitempty"`
	Path          string                    `json:"path,omitempty"`
	SHA256        string                    `json:"sha256,omitempty"`
}

func skillExportCommand(o *options, flags *flag.FlagSet, scope *scopeOptions, args []string) (any, error) {
	var req protocol.SkillDraftRequest
	flags.StringVar(&req.KnowledgeID, "id", "", "exact reviewed procedure family ID")
	flags.Int64Var(&req.Revision, "revision", 0, "required positive revision ordinal")
	flags.StringVar(&req.Visibility, "visibility", "", "select local project guidance or a portable public revision")
	task := flags.String("task", "", "declared project task JSON with procedure_parameters")
	output := flags.String("output", "", "existing physical directory for a new SKILL.md")
	if err := o.parseFlags(flags, args); err != nil {
		return parseError(flags, err)
	}
	if scope.project == "" && !scope.current {
		return nil, protocol.NewError("INVALID_SCOPE", "Select the target with --current-project or --project ID.")
	}
	var err error
	if req.Scope, err = scope.resolve(flags); err != nil {
		return nil, err
	}
	if *task == "" || *output == "" {
		return nil, invalid("Supply --task FILE and an existing directory with --output DIR.")
	}
	if err := readLearningFile(*task, &req.Task); err != nil {
		return nil, err
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	dir, err := openSkillDirectory(*output)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	db, err := databasePath(o.db)
	if err != nil {
		return nil, err
	}
	draft, err := callDaemon[protocol.SkillDraftResult](context.Background(), db, "skill-draft-v1", req)
	if err != nil {
		return nil, err
	}
	return exportSkillDraft(dir, req, draft)
}

func exportSkillDraft(dir *os.File, req protocol.SkillDraftRequest, draft protocol.SkillDraftResult) (skillExportReceipt, error) {
	receipt := skillExportReceipt{Visibility: req.Visibility, KnowledgeID: req.KnowledgeID, Revision: req.Revision,
		Disposition: draft.Disposition, Reasons: draft.Reasons, MissingFields: draft.MissingFields, Results: draft.Results}
	switch draft.Disposition {
	case "conditional", "withheld":
		if draft.Revision != nil || draft.Results != nil {
			return skillExportReceipt{}, protocol.NewError("INVALID_RESPONSE", "The daemon returned unexpected content for a conditional or withheld skill.")
		}
		return receipt, nil
	case "recommended":
		if len(draft.MissingFields) != 0 || (draft.Results != nil && draft.Results.Scope != req.Scope) {
			return skillExportReceipt{}, protocol.NewError("INVALID_RESPONSE", "The daemon returned incompatible target results for the skill.")
		}
	default:
		return skillExportReceipt{}, protocol.NewError("INVALID_RESPONSE", "The daemon returned an unknown skill disposition.")
	}
	owner := req.Scope
	if req.Visibility == "portable" {
		owner = "global"
	}
	revision := draft.Revision
	if revision == nil || revision.Scope != owner || revision.KnowledgeID != req.KnowledgeID || revision.Revision != req.Revision ||
		revision.ContractVersion != 1 || revision.Kind != "knowledge_revision" || revision.KnowledgeKind != "procedure" ||
		revision.Procedure == nil || revision.Lifecycle != "qualified" || revision.ValidateAdviceContent() != nil {
		return skillExportReceipt{}, protocol.NewError("INVALID_RESPONSE", "The daemon returned an incomplete or different procedure revision.")
	}
	if _, err := revision.Review.Canonical(); err != nil {
		return skillExportReceipt{}, protocol.NewError("INVALID_RESPONSE", "The daemon returned an incomplete review attribution.")
	}
	data, err := renderSkillDraft(*revision)
	if err != nil {
		return skillExportReceipt{}, err
	}
	if err := writeSkillFile(dir, data); err != nil {
		return skillExportReceipt{}, err
	}
	hash := sha256.Sum256(data)
	receipt.Path = filepath.Join(dir.Name(), "SKILL.md")
	receipt.SHA256 = hex.EncodeToString(hash[:])
	return receipt, nil
}

// Each directory component is opened relative to the last pinned descriptor.
func openSkillDirectory(path string) (*os.File, error) {
	if path == "" {
		return nil, invalid("Pass an explicit output directory.")
	}
	parts := strings.Split(path, string(filepath.Separator))
	for _, part := range parts {
		if part == ".." {
			return nil, invalid("Pass an existing physical output directory without parent traversal.")
		}
	}
	start := "."
	if filepath.IsAbs(path) {
		start = "/"
	}
	flags := unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW
	fd, err := unix.Open(start, flags, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		next, err := unix.Openat(fd, part, flags, 0)
		unix.Close(fd)
		if err != nil {
			return nil, invalid("Pass an existing physical output directory with no symbolic links.")
		}
		fd = next
	}
	return os.NewFile(uintptr(fd), path), nil
}

// Link the fully written file at the fixed destination. linkat fails atomically
// if another caller wins or if a file, directory or symlink already exists.
func writeSkillFile(dir *os.File, data []byte) error {
	dfd := int(dir.Fd())
	name := ".bigbrain-skill-" + rand.Text()
	fd, err := unix.Openat(dfd, name, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(dfd, name, 0)
	file := os.NewFile(uintptr(fd), name)
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := unix.Linkat(dfd, name, dfd, "SKILL.md", 0); err != nil {
		if errors.Is(err, os.ErrExist) {
			return protocol.NewError("OUTPUT_EXISTS", "SKILL.md already exists. Choose a fresh output directory.")
		}
		return err
	}
	return nil
}

// Keep reviewed text literal in Markdown. Indent every line, including lines
// after a bare carriage return, so embedded frontmatter, HTML and fences stay
// inside the code block. Placeholders are shown exactly as reviewed.
func renderSkillDraft(r protocol.KnowledgeRevision) ([]byte, error) {
	var b strings.Builder
	b.WriteString("---\nname: bigbrain-procedure-draft\ndescription: Reviewed procedure with applicability, stopping checks, and source attribution.\n---\n\n# Procedure draft\n")
	field := func(label, value string) {
		b.WriteString("\n" + label + "\n\n")
		value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
		for line := range strings.SplitSeq(value, "\n") {
			b.WriteString("    " + line + "\n")
		}
	}
	field("## Statement", r.Statement)
	b.WriteString("\n## Source revision\n")
	field("Owner", r.Scope)
	field("Family", r.KnowledgeID)
	field("Revision", fmt.Sprint(r.Revision))
	for _, clause := range []struct {
		label string
		value any
	}{{"## Applies when", r.AppliesWhen}, {"## Excluded when", r.ExcludedWhen}} {
		data, err := json.MarshalIndent(clause.value, "", "  ")
		if err != nil {
			return nil, err
		}
		field(clause.label, string(data))
	}
	p := r.Procedure
	b.WriteString("\n## Parameters\n")
	if len(p.Parameters) == 0 {
		b.WriteString("\nNone.\n")
	}
	for _, param := range p.Parameters {
		field("### {{"+param.Name+"}} ("+param.Type+")", param.Description)
	}
	b.WriteString("\n## Ordered steps\n")
	for i, step := range p.Steps {
		fmt.Fprintf(&b, "\n### Step %d\n", i+1)
		field("Action", step.Action)
		field("Expected observation", step.ExpectedObservation)
		field("Stop when", step.StopWhen)
		field("On failure", step.OnFailure)
	}
	b.WriteString("\n## Exit checks\n")
	for i, check := range p.ExitChecks {
		field(fmt.Sprintf("Check %d", i+1), check)
	}
	b.WriteString("\n## Verification recipe\n")
	for i, check := range r.VerificationRecipe {
		field(fmt.Sprintf("Check %d", i+1), check)
	}
	field("## Source example", p.SourceExample)
	field("## Approved source", r.ApprovedSource)
	b.WriteString("\n## Review\n")
	field("Reviewer", r.Review.Reviewer)
	field("Policy version", r.Review.PolicyVersion)
	field("Reviewed at", r.Review.ReviewedAt)
	return []byte(b.String()), nil
}

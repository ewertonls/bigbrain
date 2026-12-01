package protocol

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	MaxAdviceContentBytes = 8192
	MaxAdviceItems        = 5
)

type TaskAdviceRequest struct {
	Scope           string                   `json:"scope"`
	IncludeGlobal   bool                     `json:"include_global"`
	TaskID          string                   `json:"task_id"`
	Goal            string                   `json:"goal"`
	Context         TaskContext              `json:"context"`
	ContextOrigins  map[string]ContextOrigin `json:"context_origins"`
	MaxContentBytes int                      `json:"max_content_bytes"`
	MaxItems        int                      `json:"max_items"`
}

func (r TaskAdviceRequest) Validate() error {
	if err := validateProjectScope(r.Scope); err != nil {
		return err
	}
	if !validText(r.TaskID, 256) || !validLearningText(r.Goal) {
		return NewError("INVALID_REQUEST", "Supply a task ID and a nonblank goal for this advice request.")
	}
	if r.MaxContentBytes < 1 || r.MaxContentBytes > MaxAdviceContentBytes || r.MaxItems < 1 || r.MaxItems > MaxAdviceItems {
		return NewError("INVALID_REQUEST", "Select 1 to 8192 content bytes and 1 to 5 advice items.")
	}
	if err := validateContextOrigins(r.Context, r.ContextOrigins); err != nil {
		return err
	}
	_, err := CanonicalLearningJSON(r)
	return err
}

type AdviceItem struct {
	KnowledgeID        string      `json:"knowledge_id"`
	Revision           int64       `json:"revision"`
	Scope              string      `json:"scope"`
	KnowledgeKind      string      `json:"knowledge_kind"`
	Statement          string      `json:"statement,omitempty"`
	ApprovedSource     string      `json:"approved_source,omitempty"`
	AppliesWhen        Condition   `json:"applies_when,omitzero"`
	ExcludedWhen       []Condition `json:"excluded_when,omitzero"`
	VerificationRecipe []string    `json:"verification_recipe,omitempty"`
	Disposition        string      `json:"disposition"`
	Reasons            []string    `json:"reasons"`
	MissingFields      []string    `json:"missing_fields,omitempty"`
	ConflictIDs        []string    `json:"conflict_ids,omitempty"`
}

type TaskAdviceResult struct {
	Items              []AdviceItem `json:"items"`
	Content            string       `json:"content"`
	ContentBytes       int          `json:"content_bytes"`
	ContextFingerprint string       `json:"context_fingerprint"`
	Reasons            []string     `json:"reasons"`
}

func validAdviceText(kind, statement, source string, recipe []string) bool {
	return (kind == "lesson" || kind == "warning") && validLearningText(statement) &&
		validText(source, maxSourceBytes) && validProposalTexts(recipe)
}

// ValidateAdviceContent checks only the stored fields needed to render a
// complete action. Scope, live support, approval and conflicts are store gates.
func (v KnowledgeRevision) ValidateAdviceContent() error {
	if !validAdviceText(v.KnowledgeKind, v.Statement, v.ApprovedSource, v.VerificationRecipe) {
		return errors.New("advice requires a reviewed kind, statement, source and verification recipe")
	}
	return ValidateConditions(v.AppliesWhen, v.ExcludedWhen)
}

func sortedAdviceValues(values []string) []string {
	values = append([]string{}, values...)
	slices.Sort(values)
	return slices.Compact(values)
}

// Each nonempty string consumes at least its unescaped bytes in the
// response. Check the lower bound before sorting or joining a projection.
func adviceValuesFit(remaining int, groups ...[]string) bool {
	for _, values := range groups {
		if len(values) > remaining {
			return false
		}
		for _, s := range values {
			if len(s) >= remaining {
				return false
			}
			remaining -= len(s) + 1
		}
	}
	return true
}

// BuildTaskAdvice packs whole items in the order chosen by the selector.
// Inaccessible rows do not consume a slot or affect omissions and fingerprints.
func BuildTaskAdvice(r TaskAdviceRequest, items []AdviceItem, reasons []string) (TaskAdviceResult, error) {
	var out TaskAdviceResult
	if err := r.Validate(); err != nil {
		return out, err
	}
	const minimum = "No guidance."
	if r.MaxContentBytes < len(minimum) {
		return out, NewError("BUDGET_TOO_SMALL", fmt.Sprintf("The minimum advice briefing needs %d UTF-8 bytes.", len(minimum)))
	}
	if !adviceValuesFit(MaxLearningResponseBytes, reasons) {
		return out, errors.New("advice reasons exceed the response limit")
	}
	out.Items = []AdviceItem{}
	out.Reasons = slices.Clone(reasons)
	omitted := false
	for _, item := range items {
		if item.Scope != r.Scope && !(r.IncludeGlobal && item.Scope == "global") {
			continue
		}
		if len(out.Items) == r.MaxItems {
			omitted = true
			break
		}
		if item.Disposition != "recommended" && item.KnowledgeKind != "lesson" && item.KnowledgeKind != "warning" {
			item.KnowledgeKind = "unknown"
		}
		remaining := r.MaxContentBytes - len(out.Content)
		if !adviceValuesFit(remaining, []string{item.Scope, item.KnowledgeID, item.KnowledgeKind, item.Disposition},
			item.Reasons, item.MissingFields, item.ConflictIDs) ||
			item.Disposition == "recommended" && !adviceValuesFit(remaining, []string{item.Statement, item.ApprovedSource}, item.VerificationRecipe) {
			omitted = true
			continue
		}
		item.Reasons = sortedAdviceValues(item.Reasons)
		item.MissingFields = sortedAdviceValues(item.MissingFields)
		item.ConflictIDs = sortedAdviceValues(item.ConflictIDs)
		block, err := renderAdviceItem(&item, r.Context, remaining)
		if err != nil {
			return TaskAdviceResult{}, err
		}
		if block == "" {
			omitted = true
			continue
		}
		if out.Content != "" {
			block = "\n\n" + block
		}
		if len(out.Content)+len(block) > r.MaxContentBytes {
			omitted = true
			continue
		}
		out.Items = append(out.Items, item)
		out.Content += block
	}
	if omitted {
		out.Reasons = append(out.Reasons, "BUDGET_EXCLUDED")
	}
	if out.Content == "" {
		out.Content = minimum
		if len(out.Reasons) == 0 {
			out.Reasons = []string{"NO_APPLICABLE_KNOWLEDGE"}
		}
	}
	out.Reasons = sortedAdviceValues(out.Reasons)
	if len(out.Reasons) > 0 && adviceValuesFit(r.MaxContentBytes-len(out.Content), out.Reasons) {
		note := "\nReasons: " + strings.Join(out.Reasons, ", ")
		if len(out.Content)+len(note) <= r.MaxContentBytes {
			out.Content += note
		}
	}
	out.ContentBytes = len(out.Content)
	var err error
	out.ContextFingerprint, err = adviceFingerprint(r, out.Items)
	if err != nil {
		return TaskAdviceResult{}, err
	}
	// Items have already fit inside a rendered block. Top-level reason codes
	// are separate diagnostics and need not fit in the human-readable text.
	// Size the remaining JSON array before allocating the complete envelope.
	frameResult := out
	frameResult.Reasons = []string{}
	var frame bytes.Buffer
	if err := Encode(&frame, frameResult, nil); err != nil {
		return TaskAdviceResult{}, err
	}
	encodedBytes := frame.Len()
	for i, reason := range out.Reasons {
		if !validText(reason, 256) {
			return TaskAdviceResult{}, errors.New("invalid advice reason code")
		}
		b, err := json.Marshal(reason)
		if err != nil {
			return TaskAdviceResult{}, err
		}
		encodedBytes += len(b)
		if i > 0 {
			encodedBytes++
		}
	}
	if encodedBytes > MaxLearningResponseBytes {
		return TaskAdviceResult{}, errors.New("advice response exceeds its encoded limit")
	}
	return out, nil
}

// The adapter remembers the revisions it has shown for a target context.
// Ranking order, rendering limits and retrieval infrastructure are incidental.
func adviceFingerprint(r TaskAdviceRequest, items []AdviceItem) (string, error) {
	type selection struct {
		Scope, KnowledgeID, Disposition     string
		Revision                            int64
		Reasons, MissingFields, ConflictIDs []string
	}
	selected := make([]selection, 0, len(items))
	for _, item := range items {
		reasons := slices.DeleteFunc(slices.Clone(item.Reasons), func(reason string) bool {
			return reason == "RETRIEVAL_FALLBACK" || reason == "CANDIDATE_BUDGET_EXHAUSTED" || reason == "BUDGET_EXCLUDED"
		})
		selected = append(selected, selection{item.Scope, item.KnowledgeID, item.Disposition, item.Revision,
			reasons, item.MissingFields, item.ConflictIDs})
	}
	slices.SortFunc(selected, func(a, b selection) int {
		return cmp.Or(cmp.Compare(a.Scope, b.Scope), cmp.Compare(a.KnowledgeID, b.KnowledgeID), cmp.Compare(a.Revision, b.Revision))
	})
	material, err := json.Marshal(map[string]any{"scope": r.Scope, "include_global": r.IncludeGlobal,
		"task_id": r.TaskID, "goal": r.Goal, "context": r.Context, "context_origins": r.ContextOrigins, "revisions": selected})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(material)
	return hex.EncodeToString(digest[:]), nil
}

// Count unescaped string operands before marshaling an entire condition
// tree. Even a valid 64-predicate tree can exceed the largest text packet.
func conditionTextBytes(c Condition) int {
	n := len(c.Field) + len(c.Op) + len(c.Scheme)
	if c.Not != nil {
		n += conditionTextBytes(*c.Not)
	}
	for _, children := range [][]Condition{c.All, c.Any} {
		for _, child := range children {
			n += conditionTextBytes(child)
		}
	}
	switch v := c.Value.(type) {
	case string:
		n += len(v)
	case []string:
		for _, s := range v {
			n += len(s)
		}
	case []any:
		for _, value := range v {
			if s, ok := value.(string); ok {
				n += len(s)
			}
		}
	}
	return n
}

func renderAdviceItem(item *AdviceItem, context TaskContext, budget int) (string, error) {
	if !validText(item.KnowledgeID, 256) || item.Revision < 1 {
		return "", errors.New("invalid advice revision identity")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %q rev %d (%s)", item.Disposition, item.KnowledgeKind, item.KnowledgeID, item.Revision, item.Scope)
	switch item.Disposition {
	case "recommended":
		match, err := EvaluateConditions(item.AppliesWhen, item.ExcludedWhen, context)
		if err != nil || match.State != ConditionMatch || !validAdviceText(item.KnowledgeKind, item.Statement, item.ApprovedSource, item.VerificationRecipe) {
			return "", errors.New("recommendation lacks matching conditions, a source or a verification recipe")
		}
		n := conditionTextBytes(item.AppliesWhen)
		for _, c := range item.ExcludedWhen {
			n += conditionTextBytes(c)
		}
		if n > budget {
			return "", nil
		}
		// Keep every exclusion and check in the same block as the action.
		// JSON arrays preserve their boundaries even for multiline text.
		applies, err := json.Marshal(item.AppliesWhen)
		if err != nil {
			return "", err
		}
		excluded, err := json.Marshal(item.ExcludedWhen)
		if err != nil {
			return "", err
		}
		checks, err := json.Marshal(item.VerificationRecipe)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n%s\nApplies when: %s\nExcluded when: %s\nVerify: %s\nSource: %q",
			item.Statement, applies, excluded, checks, item.ApprovedSource)
	case "conditional", "withheld":
		// Deliver the gap or conflict without copying imperative source text
		// into either representation. The exact revision remains inspectable.
		item.Statement, item.ApprovedSource, item.VerificationRecipe = "", "", nil
		item.AppliesWhen, item.ExcludedWhen = Condition{}, nil
	default:
		return "", errors.New("invalid advice disposition")
	}
	if len(item.Reasons) != 0 {
		fmt.Fprintf(&b, "\nReasons: %s", strings.Join(item.Reasons, ", "))
	}
	if len(item.MissingFields) != 0 {
		fmt.Fprintf(&b, "\nMissing context: %s", strings.Join(item.MissingFields, ", "))
	}
	if len(item.ConflictIDs) != 0 {
		fmt.Fprintf(&b, "\nConflicts: %s", strings.Join(item.ConflictIDs, ", "))
	}
	return b.String(), nil
}

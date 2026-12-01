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
	"unicode/utf8"
)

const (
	MaxAdviceContentBytes = 8192
	MaxAdviceItems        = 5
	maxAdviceTextBytes    = 1200
	maxAdviceSourceBytes  = 350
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

type AdviceConflict struct {
	ReviewID           string `json:"review_id"`
	SupportingID       string `json:"supporting_id"`
	ContraryID         string `json:"contrary_id"`
	SupportingRevision int64  `json:"supporting_revision,omitempty"`
	ContraryRevision   int64  `json:"contrary_revision,omitempty"`
}

type AdviceItem struct {
	Procedure           *Procedure         `json:"procedure,omitempty"`
	ProcedureParameters *ProcedureBindings `json:"procedure_parameters,omitempty"`
	TransferResults     *TransferResults   `json:"transfer_results,omitempty"`
	KnowledgeID         string             `json:"knowledge_id"`
	Revision            int64              `json:"revision"`
	Scope               string             `json:"scope"`
	KnowledgeKind       string             `json:"knowledge_kind"`
	Statement           string             `json:"statement,omitempty"`
	ApprovedSource      string             `json:"approved_source,omitempty"`
	AppliesWhen         Condition          `json:"applies_when,omitzero"`
	ExcludedWhen        []Condition        `json:"excluded_when,omitzero"`
	VerificationRecipe  []string           `json:"verification_recipe,omitempty"`
	Disposition         string             `json:"disposition"`
	Reasons             []string           `json:"reasons"`
	MissingFields       []string           `json:"missing_fields,omitempty"`
	ConflictIDs         []string           `json:"conflict_ids,omitempty"`
	Conflicts           []AdviceConflict   `json:"conflicts,omitempty"`
	NextCheck           string             `json:"next_check,omitempty"`
}

type TaskAdviceResult struct {
	CoverageState      string              `json:"coverage_state"`
	OmittedItems       int                 `json:"omitted_items"`
	Items              []AdviceItem        `json:"items"`
	Content            string              `json:"content"`
	ContentBytes       int                 `json:"content_bytes"`
	ContextFingerprint string              `json:"context_fingerprint"`
	Reasons            []string            `json:"reasons"`
	Preference         *PreferenceDecision `json:"preference,omitempty"`
}

func validAdviceText(kind, statement, source string, recipe []string) bool {
	return (kind == "lesson" || kind == "warning") && validLearningText(statement) &&
		validText(source, maxSourceBytes) && validProposalTexts(recipe)
}

func validStructuredAdvice(scope, kind, statement, source string, checks []string, procedure *Procedure) bool {
	if kind == "procedure" {
		return scope != "global" && procedure != nil && procedure.ValidateGuidance(statement, checks) == nil && validText(source, maxSourceBytes)
	}
	return procedure == nil && validAdviceText(kind, statement, source, checks)
}

// ValidateAdviceContent checks only the stored fields needed to render a
// complete action. Scope, live support, approval and conflicts are store gates.
func (v KnowledgeRevision) ValidateAdviceContent() error {
	if v.RevertRevision != nil && (v.Scope == "global" || v.Revision < 3 || *v.RevertRevision < 1 || *v.RevertRevision >= v.Revision-1) {
		return errors.New("a local restore must identify an ordinal earlier than the replaced head")
	}
	if !validStructuredAdvice(v.Scope, v.KnowledgeKind, v.Statement, v.ApprovedSource, v.VerificationRecipe, v.Procedure) {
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
	for _, reason := range reasons {
		if !validText(reason, 256) || strings.ContainsAny(reason, "\r\n") {
			return out, errors.New("invalid advice reason code")
		}
	}
	out.Reasons = sortedAdviceValues(reasons)
	hasVisible := slices.ContainsFunc(items, func(it AdviceItem) bool { return it.Scope == r.Scope || r.IncludeGlobal && it.Scope == "global" })
	if !hasVisible && len(out.Reasons) == 0 {
		out.Reasons = []string{"NO_APPLICABLE_KNOWLEDGE"}
	}
	// First reserve the known reasons. If any visible unit does not fit,
	// reserve the omission reason as well and refill with complete units.
	for {
		note := ""
		if len(out.Reasons) > 0 {
			note = "\nReasons: " + strings.Join(out.Reasons, ", ")
		}
		if r.MaxContentBytes < len(minimum)+len(note) {
			// The compact empty skeleton already describes a completed no-match.
			if len(out.Reasons) == 1 && out.Reasons[0] == "NO_APPLICABLE_KNOWLEDGE" {
				note = ""
			} else {
				return TaskAdviceResult{}, NewError("BUDGET_TOO_SMALL", fmt.Sprintf("The minimum briefing with its reasons needs %d UTF-8 bytes.", len(minimum)+len(note)))
			}
		}
		packed, err := packAdviceItems(r, items, r.MaxContentBytes-len(note))
		if err != nil {
			return TaskAdviceResult{}, err
		}
		out.Items, out.Content, out.OmittedItems = packed.Items, packed.Content, packed.OmittedItems
		if len(packed.Reasons) > 0 {
			combined := sortedAdviceValues(append(slices.Clone(out.Reasons), packed.Reasons...))
			if !slices.Equal(combined, out.Reasons) {
				out.Reasons = combined
				continue
			}
		}
		if out.Content == "" {
			out.Content = minimum
		}
		out.Content += note
		break
	}
	switch {
	case slices.Contains(out.Reasons, "CANDIDATE_BUDGET_EXHAUSTED"):
		out.CoverageState = "INCOMPLETE"
	case slices.Contains(out.Reasons, "NO_APPLICABLE_KNOWLEDGE"):
		out.CoverageState = "NO_APPLICABLE"
	default:
		out.CoverageState = "MATCHED"
	}
	out.ContentBytes = len(out.Content)
	var err error
	out.ContextFingerprint, err = adviceFingerprint(r, out.Items)
	if err != nil {
		return TaskAdviceResult{}, err
	}
	// Both the projected items and diagnostics now fit a bounded text packet.
	var frame bytes.Buffer
	if err := Encode(&frame, out, nil); err != nil {
		return TaskAdviceResult{}, err
	}
	if frame.Len() > MaxLearningResponseBytes {
		return TaskAdviceResult{}, errors.New("advice response exceeds its encoded limit")
	}
	return out, nil
}

// AdviceSourceExcerpt keeps the original attribution in revision history and
// bounds its UTF-8 display label in both kinds of task briefing.
func AdviceSourceExcerpt(source string) string {
	if len(source) <= maxAdviceSourceBytes {
		return source
	}
	n := maxAdviceSourceBytes - len("…")
	for !utf8.RuneStart(source[n]) {
		n--
	}
	return source[:n] + "…"
}

func packAdviceItems(r TaskAdviceRequest, items []AdviceItem, limit int) (TaskAdviceResult, error) {
	var out TaskAdviceResult
	out.Items = []AdviceItem{}
	omit := func(item AdviceItem) {
		out.OmittedItems++
		if out.OmittedItems == 1 {
			out.Reasons = append(out.Reasons, "BUDGET_EXCLUDED")
		}
		if slices.Contains(item.Reasons, "CONFLICT_UNRESOLVED") && !slices.Contains(out.Reasons, "CONFLICT_UNRESOLVED") {
			out.Reasons = append(out.Reasons, "CONFLICT_UNRESOLVED")
		}
	}
	for _, item := range items {
		if item.Scope != r.Scope && !(r.IncludeGlobal && item.Scope == "global") {
			continue
		}
		if t := item.TransferResults; t != nil && (item.Scope != "global" || t.Scope != r.Scope) {
			return TaskAdviceResult{}, errors.New("transfer results must belong to the requesting project and an exact public revision")
		}
		if len(out.Items) == r.MaxItems {
			omit(item)
			continue
		}
		if item.Disposition != "recommended" && item.KnowledgeKind != "lesson" && item.KnowledgeKind != "warning" && item.KnowledgeKind != "procedure" {
			item.KnowledgeKind = "unknown"
		}
		if item.Disposition == "recommended" {
			textBytes := len(item.Statement)
			for _, step := range item.VerificationRecipe {
				textBytes += len(step)
			}
			if textBytes > maxAdviceTextBytes {
				omit(item)
				continue
			}
			item.ApprovedSource = AdviceSourceExcerpt(item.ApprovedSource)
		}
		remaining := limit - len(out.Content)
		if !adviceValuesFit(remaining, []string{item.Scope, item.KnowledgeID, item.KnowledgeKind, item.Disposition},
			item.Reasons, item.MissingFields, item.ConflictIDs) ||
			item.Disposition == "recommended" && !adviceValuesFit(remaining, []string{item.Statement, item.ApprovedSource}, item.VerificationRecipe) {
			omit(item)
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
			omit(item)
			continue
		}
		if out.Content != "" {
			block = "\n\n" + block
		}
		if len(out.Content)+len(block) > limit {
			omit(item)
			continue
		}
		out.Items = append(out.Items, item)
		out.Content += block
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
		Conflicts                           []AdviceConflict `json:",omitempty"`
		TransferResults                     *TransferResults `json:",omitempty"`
	}
	selected := make([]selection, 0, len(items))
	for _, item := range items {
		reasons := slices.DeleteFunc(slices.Clone(item.Reasons), func(reason string) bool {
			return reason == "RETRIEVAL_FALLBACK" || reason == "CANDIDATE_BUDGET_EXHAUSTED" || reason == "BUDGET_EXCLUDED"
		})
		selected = append(selected, selection{item.Scope, item.KnowledgeID, item.Disposition, item.Revision,
			reasons, item.MissingFields, item.ConflictIDs, item.Conflicts, item.TransferResults})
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
		if err != nil || match.State != ConditionMatch || !validStructuredAdvice(item.Scope, item.KnowledgeKind, item.Statement, item.ApprovedSource, item.VerificationRecipe, item.Procedure) {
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
		fmt.Fprintf(&b, "\n%q\nApplies when: %s\nExcluded when: %s\nVerify: %s\nSource: %q",
			item.Statement, applies, excluded, checks, item.ApprovedSource)
		if item.Procedure != nil {
			if item.ProcedureParameters == nil {
				return "", errors.New("procedure recommendation requires explicit parameter bindings")
			}
			block, err := renderProcedure(item.Procedure, *item.ProcedureParameters)
			if err != nil {
				return "", err
			}
			b.WriteString(block)
		} else if item.ProcedureParameters != nil {
			return "", errors.New("parameter bindings require a procedure")
		}
	case "conditional", "withheld":
		item.Procedure, item.ProcedureParameters = nil, nil
		// Deliver the gap or conflict without copying imperative source text
		// into either representation. The exact revision remains inspectable.
		item.Statement, item.ApprovedSource, item.VerificationRecipe = "", "", nil
		item.AppliesWhen, item.ExcludedWhen = Condition{}, nil
	default:
		return "", errors.New("invalid advice disposition")
	}
	if t := item.TransferResults; t != nil {
		fmt.Fprintf(&b, "\nTransfer %s in %q. Applied decisions %d, distinct episodes %d.", t.State, t.Scope, t.Applications, t.Episodes)
		if t.State == "observed" || t.State == "incomplete" {
			fmt.Fprintf(&b, " Verified outcomes by episode (%d success, %d failure, %d partial). Assessed usefulness by episode (%d helpful, %d neutral, %d harmful).", t.VerifiedSuccess, t.VerifiedFailure, t.VerifiedPartial, t.Helpful, t.Neutral, t.Harmful)
		}
		if t.State == "incomplete" {
			b.WriteString(" Counts cover the inspected records only.")
		}
	}
	if len(item.Reasons) != 0 {
		fmt.Fprintf(&b, "\nReasons: %s", strings.Join(item.Reasons, ", "))
	}
	if len(item.MissingFields) != 0 {
		fmt.Fprintf(&b, "\nMissing context: %s", strings.Join(item.MissingFields, ", "))
	}
	if len(item.Conflicts) > 0 {
		for _, pair := range item.Conflicts {
			switch {
			case pair.SupportingRevision == 0 && pair.ContraryRevision == 0:
				fmt.Fprintf(&b, "\nReview %q: supporting %q, contrary %q", pair.ReviewID, pair.SupportingID, pair.ContraryID)
			case pair.SupportingRevision > 0 && pair.ContraryRevision > 0:
				fmt.Fprintf(&b, "\nReview %q: supporting %q rev %d, contrary %q rev %d", pair.ReviewID, pair.SupportingID, pair.SupportingRevision, pair.ContraryID, pair.ContraryRevision)
			default:
				return "", errors.New("a revision conflict requires two positive ordinals")
			}
		}
	} else if len(item.ConflictIDs) > 0 {
		fmt.Fprintf(&b, "\nConflicts: %s", strings.Join(item.ConflictIDs, ", "))
	}
	switch {
	case slices.Contains(item.Reasons, "PARAMETER_MISSING"):
		item.NextCheck = "Supply the missing inputs and verify the task facts before requesting this procedure again."
	case slices.Contains(item.Reasons, "PARAMETER_MISMATCH"):
		item.NextCheck = "Check the declared parameter types before requesting this procedure again."
	case len(item.MissingFields) > 0:
		item.NextCheck = "Verify the missing task facts and request advice again."
	case slices.Contains(item.Reasons, "CONFLICT_UNRESOLVED"):
		item.NextCheck = "Inspect the visible review and resolve the competing claims before using this revision."
	case slices.Contains(item.Reasons, "EVIDENCE_STALE"):
		item.NextCheck = "Review the current source evidence before using this revision."
	case slices.Contains(item.Reasons, "CONTEXT_MISMATCH"):
		item.NextCheck = "Check the target against this revision’s conditions."
	case slices.Contains(item.Reasons, "LEGACY_UNQUALIFIED"):
		item.NextCheck = "Obtain an attributed review of the evidence and conditions."
	}
	if item.NextCheck != "" {
		fmt.Fprintf(&b, "\nNext check: %s", item.NextCheck)
	}
	return b.String(), nil
}

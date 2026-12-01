package protocol

import "slices"

// A condition is one all/any/not group or one typed predicate.
type Condition struct {
	All    []Condition `json:"all,omitempty"`
	Any    []Condition `json:"any,omitempty"`
	Not    *Condition  `json:"not,omitempty"`
	Field  string      `json:"field,omitempty"`
	Op     string      `json:"op,omitempty"`
	Scheme string      `json:"scheme,omitempty"`
	Value  any         `json:"value,omitempty"`
}

type ConditionState string

const (
	ConditionMatch    ConditionState = "match"
	ConditionMismatch ConditionState = "mismatch"
	ConditionUnknown  ConditionState = "unknown"
)

type ConditionResult struct {
	State   ConditionState `json:"state"`
	Missing []string       `json:"missing,omitempty"`
}

func ValidateConditions(required Condition, excluded []Condition) error {
	return validateConditions(&required, excluded)
}

func validateConditions(required *Condition, excluded []Condition) error {
	if excluded == nil || len(excluded) > 16 {
		return NewError("INVALID_REQUEST", "Supply an explicit array of up to 16 excluded conditions.")
	}
	budget := 64
	if required != nil {
		if err := required.validate(1, &budget); err != nil {
			return err
		}
	}
	for _, condition := range excluded {
		if err := condition.validate(1, &budget); err != nil {
			return err
		}
	}
	return nil
}

func (c Condition) validate(depth int, remaining *int) error {
	if depth > 8 {
		return NewError("INVALID_REQUEST", "A condition tree exceeds 8 levels.")
	}
	if c.All == nil && c.Any == nil && c.Not == nil {
		if *remaining == 0 {
			return NewError("INVALID_REQUEST", "Applicability and exclusions exceed 64 predicates.")
		}
		*remaining--
		return c.validatePredicate()
	}
	if c.Field != "" || c.Op != "" || c.Scheme != "" || c.Value != nil ||
		c.All != nil && c.Any != nil || c.Not != nil && (c.All != nil || c.Any != nil) {
		return NewError("INVALID_REQUEST", "A condition must contain exactly one predicate or logical operator.")
	}
	if c.Not != nil {
		return c.Not.validate(depth+1, remaining)
	}
	children := c.All
	if children == nil {
		children = c.Any
	}
	if len(children) < 1 || len(children) > 16 {
		return NewError("INVALID_REQUEST", "An all or any condition requires 1 to 16 children.")
	}
	for _, child := range children {
		if err := child.validate(depth+1, remaining); err != nil {
			return err
		}
	}
	return nil
}

func (c Condition) validatePredicate() error {
	validOperand := func(value any) bool {
		if !validFact(c.Field, value) {
			return false
		}
		return !versionField(c.Field) || validSemver(value.(string))
	}
	switch c.Op {
	case "eq":
		if c.Scheme == "" && validOperand(c.Value) {
			return nil
		}
	case "in":
		values := conditionValues(c.Value)
		if c.Scheme != "" || len(values) < 1 || len(values) > 32 {
			break
		}
		seen := make(map[any]bool, len(values))
		for _, value := range values {
			if !validOperand(value) || seen[value] {
				return NewError("INVALID_REQUEST", "Predicate in requires unique values of the documented field type.")
			}
			seen[value] = true
		}
		return nil
	case "version_gte", "version_lt":
		if c.Scheme == "semver" && versionField(c.Field) && validOperand(c.Value) {
			return nil
		}
	}
	return NewError("INVALID_REQUEST", "Unsupported condition field, operator, scheme or operand.")
}

// The JSON decoder supplies []any. Typed Go callers can use the corresponding
// scalar slice without first boxing each value.
func conditionValues(value any) []any {
	switch v := value.(type) {
	case []any:
		return v
	case []string:
		return scalarValues(v)
	case []bool:
		return scalarValues(v)
	}
	return nil
}

func scalarValues[T string | bool](items []T) []any {
	if len(items) > 32 {
		return nil
	}
	values := make([]any, len(items))
	for i, v := range items {
		values[i] = v
	}
	return values
}

// EvaluateConditions validates every branch before deciding eligibility. A
// definite mismatch or matching exclusion suppresses irrelevant missing facts.
func EvaluateConditions(required Condition, excluded []Condition, context TaskContext) (ConditionResult, error) {
	return evaluateConditions(&required, excluded, context)
}

func evaluateConditions(required *Condition, excluded []Condition, context TaskContext) (ConditionResult, error) {
	if err := validateConditions(required, excluded); err != nil {
		return ConditionResult{}, err
	}
	if err := context.Validate(); err != nil {
		return ConditionResult{}, err
	}
	result := ConditionResult{State: ConditionMatch}
	if required != nil {
		result = required.evaluate(context)
		if result.State == ConditionMismatch {
			return result, nil
		}
	}
	exclusion := evaluateGroup(excluded, context, ConditionMatch)
	switch exclusion.State {
	case ConditionMatch:
		return ConditionResult{State: ConditionMismatch}, nil
	case ConditionUnknown:
		result.State = ConditionUnknown
		result.Missing = append(result.Missing, exclusion.Missing...)
	}
	slices.Sort(result.Missing)
	result.Missing = slices.Compact(result.Missing)
	return result, nil
}

func (c Condition) evaluate(context TaskContext) ConditionResult {
	switch {
	case c.All != nil:
		return evaluateGroup(c.All, context, ConditionMismatch)
	case c.Any != nil:
		return evaluateGroup(c.Any, context, ConditionMatch)
	case c.Not != nil:
		result := c.Not.evaluate(context)
		result.State = negate(result.State)
		return result
	}
	value, present := context[c.Field]
	if !present || versionField(c.Field) && !validSemver(value.(string)) {
		return ConditionResult{State: ConditionUnknown, Missing: []string{c.Field}}
	}
	var match bool
	switch c.Op {
	case "eq":
		match = value == c.Value
	case "in":
		match = slices.Contains(conditionValues(c.Value), value)
	case "version_gte":
		match = compareSemver(value.(string), c.Value.(string)) >= 0
	case "version_lt":
		match = compareSemver(value.(string), c.Value.(string)) < 0
	}
	if match {
		return ConditionResult{State: ConditionMatch}
	}
	return ConditionResult{State: ConditionMismatch}
}

// One mismatch decides all, and one match decides any. With no decisive child,
// only unknown children can still change the result.
func evaluateGroup(children []Condition, context TaskContext, decisive ConditionState) ConditionResult {
	result := ConditionResult{State: negate(decisive)}
	for _, child := range children {
		childResult := child.evaluate(context)
		switch childResult.State {
		case decisive:
			return ConditionResult{State: decisive}
		case ConditionUnknown:
			result.State = ConditionUnknown
			result.Missing = append(result.Missing, childResult.Missing...)
		}
	}
	return result
}

func negate(s ConditionState) ConditionState {
	switch s {
	case ConditionMatch:
		return ConditionMismatch
	case ConditionMismatch:
		return ConditionMatch
	default:
		return ConditionUnknown
	}
}

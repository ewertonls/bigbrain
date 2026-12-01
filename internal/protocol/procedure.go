package protocol

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

var procedureParameterName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

type ProcedureParameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

type ProcedureStep struct {
	Action              string `json:"action"`
	ExpectedObservation string `json:"expected_observation"`
	StopWhen            string `json:"stop_when"`
	OnFailure           string `json:"on_failure"`
}

type Procedure struct {
	Parameters    []ProcedureParameter `json:"parameters"`
	Steps         []ProcedureStep      `json:"steps"`
	SourceExample string               `json:"source_example"`
	ExitChecks    []string             `json:"exit_checks"`
}

func (p Procedure) Validate() error {
	return p.validate("", nil)
}

// The statement and verification recipe accompany the steps in an actionable
// briefing. Their placeholders share the procedure's declared parameters.
func (p Procedure) ValidateGuidance(statement string, recipe []string) error {
	if !validLearningText(statement) || !validProposalTexts(recipe) {
		return NewError("INVALID_REQUEST", "A procedure requires a bounded statement and verification recipe.")
	}
	return p.validate(statement, recipe)
}

func (p Procedure) validate(statement string, recipe []string) error {
	if p.Parameters == nil || len(p.Parameters) > 12 || len(p.Steps) < 1 || len(p.Steps) > 12 ||
		len(p.ExitChecks) < 1 || len(p.ExitChecks) > 12 {
		return NewError("INVALID_REQUEST", "Supply an explicit list of up to 12 parameters, 1 to 12 ordered steps, and 1 to 12 exit checks.")
	}
	if !validText(p.SourceExample, 2048) || strings.Contains(p.SourceExample, "{{") || strings.Contains(p.SourceExample, "}}") {
		return NewError("INVALID_REQUEST", "Supply a concrete source example of up to 2048 bytes without parameter references.")
	}
	// A false entry is declared but has not yet been used by a step.
	names := make(map[string]bool, len(p.Parameters))
	for _, param := range p.Parameters {
		_, duplicate := names[param.Name]
		if !procedureParameterName.MatchString(param.Name) || duplicate || !validText(param.Description, 512) ||
			(param.Type != "string" && param.Type != "boolean" && param.Type != "integer") {
			return NewError("INVALID_REQUEST", "Declare unique named string, boolean or integer parameters with descriptions of up to 512 bytes.")
		}
		names[param.Name] = false
	}
	for _, param := range p.Parameters {
		if !validProcedureReferences(param.Description, names, false) {
			return NewError("INVALID_REQUEST", "A parameter description contains an undeclared or malformed reference.")
		}
	}
	for _, step := range p.Steps {
		for _, field := range []string{step.Action, step.ExpectedObservation, step.StopWhen, step.OnFailure} {
			if !validText(field, 1024) || !validProcedureReferences(field, names, true) {
				return NewError("INVALID_REQUEST", "Every step field requires 1 to 1024 bytes of text and well-formed references to declared parameters.")
			}
		}
	}
	for _, used := range names {
		if !used {
			return NewError("INVALID_REQUEST", "Each declared parameter must appear in at least one step.")
		}
	}
	for _, check := range p.ExitChecks {
		if !validText(check, 1024) || !validProcedureReferences(check, names, false) {
			return NewError("INVALID_REQUEST", "Supply exit checks of up to 1024 bytes with valid parameter references.")
		}
	}
	if !validProcedureReferences(statement, names, false) {
		return NewError("INVALID_REQUEST", "The procedure statement contains an undeclared or malformed reference.")
	}
	for _, check := range recipe {
		if !validProcedureReferences(check, names, false) {
			return NewError("INVALID_REQUEST", "The procedure verification recipe contains an undeclared or malformed reference.")
		}
	}
	encoded, err := json.Marshal(p)
	if err != nil || len(encoded) > 16<<10 {
		return NewError("INVALID_REQUEST", "The encoded procedure body exceeds 16384 bytes.")
	}
	return nil
}

// Placeholders are inert references. Single braces remain available for
// literal prose, paths and code. Paired delimiters must enclose one known name.
func validProcedureReferences(text string, names map[string]bool, markUsed bool) bool {
	for {
		start, end := strings.Index(text, "{{"), strings.Index(text, "}}")
		if start < 0 && end < 0 {
			return true
		}
		if start < 0 || end < start || strings.HasPrefix(text[end+2:], "}") {
			return false
		}
		name := text[start+2 : end]
		if _, ok := names[name]; !ok {
			return false
		}
		if markUsed {
			names[name] = true
		}
		text = text[end+2:]
	}
}

type ProcedureBindings map[string]any

// Advice responses can pass through ordinary json.Unmarshal on the client.
// Retain integer tokens there as well as in the strict request decoder.
func (b *ProcedureBindings) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var values map[string]any
	if err := dec.Decode(&values); err != nil {
		return err
	}
	*b = values
	return nil
}

func procedureBindingType(value any) string {
	switch v := value.(type) {
	case string:
		if validPlainText(v, 512) {
			return "string"
		}
	case bool:
		return "boolean"
	case int, int64:
		return "integer"
	case json.Number:
		if _, err := v.Int64(); err == nil && json.Valid([]byte(v)) {
			return "integer"
		}
	}
	return ""
}

func (b ProcedureBindings) Validate() error {
	if b == nil || len(b) > 64 {
		return NewError("INVALID_REQUEST", "Supply an object of up to 64 procedure parameter bindings.")
	}
	for name, value := range b {
		if !procedureParameterName.MatchString(name) || procedureBindingType(value) == "" {
			return NewError("INVALID_REQUEST", "Supply named bounded strings, booleans or signed 64-bit integers as procedure parameters.")
		}
	}
	return nil
}

// A single task can supply values for multiple candidate procedures. Only a
// procedure's own parameters determine its compatibility.
func (p Procedure) Evaluate(bindings ProcedureBindings) (ConditionResult, error) {
	if err := p.Validate(); err != nil {
		return ConditionResult{}, err
	}
	if err := bindings.Validate(); err != nil {
		return ConditionResult{}, err
	}
	result := ConditionResult{State: ConditionMatch}
	for _, param := range p.Parameters {
		value, ok := bindings[param.Name]
		if !ok {
			result.State = ConditionUnknown
			result.Missing = append(result.Missing, param.Name)
		} else if procedureBindingType(value) != param.Type {
			return ConditionResult{State: ConditionMismatch}, nil
		}
	}
	slices.Sort(result.Missing)
	return result, nil
}

type ProcedureAdviceRequest struct {
	TaskAdviceRequest
	Preference          *PreferenceQuery   `json:"preference,omitempty"`
	ProcedureParameters *ProcedureBindings `json:"procedure_parameters,omitempty"`
}

func (r ProcedureAdviceRequest) Validate() error {
	if err := r.TaskAdviceRequest.Validate(); err != nil {
		return err
	}
	if r.ProcedureParameters == nil {
		return NewError("INVALID_REQUEST", "Supply procedure_parameters as an explicit object for procedure advice.")
	}
	if err := r.ProcedureParameters.Validate(); err != nil {
		return err
	}
	if r.Preference != nil {
		if err := r.Preference.Validate(); err != nil {
			return err
		}
	}
	_, err := CanonicalLearningJSON(r)
	return err
}

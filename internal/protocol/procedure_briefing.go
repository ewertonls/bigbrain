package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func (r *TaskAdviceResult) BindProcedureContext(inputs ProcedureBindings) error {
	// The visible input assignment belongs to this decision even when an item
	// is withheld. Never change existing task-only fingerprints.
	data, err := json.Marshal(struct {
		Advice string
		Inputs ProcedureBindings
	}{r.ContextFingerprint, inputs})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	r.ContextFingerprint = hex.EncodeToString(sum[:])
	return nil
}

func renderProcedure(p *Procedure, inputs ProcedureBindings) (string, error) {
	match, err := p.Evaluate(inputs)
	if err != nil || match.State != ConditionMatch || len(inputs) != len(p.Parameters) {
		return "", errors.New("procedure requires a complete set of declared inputs")
	}
	var b strings.Builder
	// Values travel as quoted data next to their template. This surface never
	// interpolates commands or asks a shell to interpret a step.
	for _, parameter := range p.Parameters {
		value, err := json.Marshal(inputs[parameter.Name])
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\nParameter %q (%s): %s — %q", parameter.Name, parameter.Type, value, parameter.Description)
	}
	fmt.Fprintf(&b, "\nSource example: %q", p.SourceExample)
	for i, step := range p.Steps {
		fmt.Fprintf(&b, "\nStep %d: %q\nExpected: %q\nStop when: %q\nOn failure: %q", i+1, step.Action, step.ExpectedObservation, step.StopWhen, step.OnFailure)
	}
	for _, check := range p.ExitChecks {
		fmt.Fprintf(&b, "\nExit check: %q", check)
	}
	return b.String(), nil
}

package store

import "github.com/ewertonls/bigbrain/internal/protocol"

func (s *Store) ProcedureAdvice(r protocol.ProcedureAdviceRequest) (protocol.TaskAdviceResult, error) {
	if err := r.Validate(); err != nil {
		return protocol.TaskAdviceResult{}, err
	}
	return s.adviceWithInputs(r.TaskAdviceRequest, r.Preference, r.ProcedureParameters)
}

func (s *Store) adviceWithInputs(task protocol.TaskAdviceRequest, pref *protocol.PreferenceQuery, bindings *protocol.ProcedureBindings) (protocol.TaskAdviceResult, error) {
	var empty protocol.TaskAdviceResult
	var decision protocol.PreferenceDecision
	if pref != nil {
		var err error
		decision, err = s.preferenceDecision(protocol.PreferenceAdviceRequest{TaskAdviceRequest: task, Preference: pref})
		if err != nil {
			return empty, err
		}
		task.MaxContentBytes -= len(decision.BriefingLine()) + 2
		if task.MaxContentBytes < len("No guidance.") {
			return empty, protocol.NewError("BUDGET_TOO_SMALL", "Increase max_content_bytes to fit the preference decision and task guidance.")
		}
	}
	var transfers map[string]*protocol.TransferResults
	if task.IncludeGlobal {
		transfers = make(map[string]*protocol.TransferResults)
	}
	result, err := s.taskAdvice(task, adviceInspectionLimit, adviceConflictLimit, transfers, bindings)
	if err != nil {
		return empty, err
	}
	if pref != nil {
		if err := result.AttachPreference(*pref, decision); err != nil {
			return empty, err
		}
	}
	if bindings != nil {
		if err := result.BindProcedureContext(*bindings); err != nil {
			return empty, err
		}
	}
	return result, nil
}

// Gate the typed inputs after support, conflict and task conditions, before
// ranking. Only a fully applicable procedure can carry instructions or values.
func gateProcedure(p *protocol.Procedure, bindings *protocol.ProcedureBindings, item *protocol.AdviceItem) {
	if bindings == nil {
		item.Disposition, item.Reasons = "withheld", []string{"PROCEDURE_INPUTS_REQUIRED"}
		return
	}
	check, err := p.Evaluate(*bindings)
	if err != nil || check.State == protocol.ConditionMismatch {
		item.Disposition, item.Reasons = "withheld", []string{"PARAMETER_MISMATCH"}
		item.MissingFields = nil
		return
	}
	if check.State == protocol.ConditionUnknown {
		item.Disposition = "conditional"
		item.Reasons = append(item.Reasons, "PARAMETER_MISSING")
		for _, name := range check.Missing {
			item.MissingFields = append(item.MissingFields, "procedure_parameters."+name)
		}
		return
	}
	if item.Disposition == "recommended" {
		inputs := make(protocol.ProcedureBindings, len(p.Parameters))
		for _, parameter := range p.Parameters {
			inputs[parameter.Name] = (*bindings)[parameter.Name]
		}
		item.Procedure, item.ProcedureParameters = p, &inputs
	}
}

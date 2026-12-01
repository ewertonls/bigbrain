package protocol

type ApplicationReadRequest struct {
	Scope         string `json:"scope"`
	ApplicationID string `json:"application_id"`
	EventID       string `json:"event_id"`
}

func (r ApplicationReadRequest) Validate() error {
	if err := validateProjectScope(r.Scope); err != nil {
		return err
	}
	if (r.ApplicationID == "") == (r.EventID == "") ||
		r.ApplicationID != "" && !validText(r.ApplicationID, 256) || r.EventID != "" && !validText(r.EventID, 256) {
		return NewError("INVALID_REQUEST", "Select exactly one application ID or event ID in the project.")
	}
	return nil
}

type ApplicationReadResult struct {
	Events []ApplicationReadRecord `json:"events"`
}

package protocol

type PublicationNoticesRequest struct {
	Scope string `json:"scope"`
	After string `json:"after"`
	Limit int    `json:"limit"`
}

func (r PublicationNoticesRequest) Validate() error {
	if err := validateProjectScope(r.Scope); err != nil {
		return err
	}
	if r.After != "" && !validText(r.After, 280) || r.Limit < 1 || r.Limit > MaxQueryLimit {
		return NewError("INVALID_REQUEST", "Supply a valid publication cursor and a limit from 1 to 100.")
	}
	return nil
}

type PublicationNotice struct {
	PublicationID   string `json:"publication_id"`
	PublicationKind string `json:"publication_kind"`
}

type PublicationNoticesResult struct {
	Notices    []PublicationNotice `json:"notices"`
	NextCursor string              `json:"next_cursor,omitempty"`
}

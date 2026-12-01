package protocol

import (
	"encoding/base64"
	"strings"
)

type ExperienceListRequest struct {
	Scope  string `json:"scope"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

func (r ExperienceListRequest) Validate() error {
	if err := validateProjectScope(r.Scope); err != nil {
		return err
	}
	if r.Limit < 0 || r.Limit > MaxQueryLimit {
		return NewError("INVALID_REQUEST", "Supply a page limit from 1 to 100.")
	}
	_, _, err := r.Position()
	return err
}

// The keyset position survives deletion of the previous page's last row.
// Bind it to its original scope without retaining server-side browsing state.
func (r ExperienceListRequest) Position() (string, string, error) {
	if r.Cursor == "" {
		return "", "", nil
	}
	if len(r.Cursor) <= 640 {
		raw, err := base64.RawURLEncoding.Strict().DecodeString(r.Cursor)
		parts := strings.Split(string(raw), "\x00")
		if err == nil && len(parts) == 3 && parts[0] == r.Scope && validText(parts[2], 256) {
			if stamp, err := canonicalTimestamp(parts[1]); err == nil && stamp == parts[1] &&
				r.Cursor == ExperienceListCursor(r.Scope, stamp, parts[2]) {
				return stamp, parts[2], nil
			}
		}
	}
	return "", "", NewError("INVALID_REQUEST", "Use an experience cursor from the selected project.")
}

func ExperienceListCursor(scope, recordedAt, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(scope + "\x00" + recordedAt + "\x00" + id))
}

type ExperienceSummary struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	Goal      string `json:"goal"`
	StartedAt string `json:"started_at"`
}

func (s ExperienceSummary) Validate() error {
	stamp, err := canonicalTimestamp(s.StartedAt)
	if !validText(s.ID, 256) || !validText(s.TaskID, 256) || !validLearningText(s.Goal) || err != nil || stamp != s.StartedAt {
		return NewError("INVALID_REQUEST", "Expected an identified experience with a recorded goal and start time.")
	}
	return nil
}

type ExperienceListResult struct {
	Experiences []ExperienceSummary `json:"experiences"`
	NextCursor  string              `json:"next_cursor,omitempty"`
}

type ExperienceCandidate struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	Statement   string `json:"statement"`
	KnowledgeID string `json:"knowledge_id,omitempty"`
	Revision    int64  `json:"revision,omitempty"`
}

type ExperienceInspectResult struct {
	ExperienceReadResult
	Candidates          []ExperienceCandidate `json:"candidates"`
	CandidatesTruncated bool                  `json:"candidates_truncated"`
}

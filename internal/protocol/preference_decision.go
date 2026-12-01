package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// A preference answers a caller-selected topic separately from ranked technical
// guidance. Conditional and withheld decisions do not carry an actionable value.
type PreferenceDecision struct {
	Topic         string   `json:"topic"`
	Disposition   string   `json:"disposition"`
	Reason        string   `json:"reason"`
	Value         string   `json:"value,omitempty"`
	PreferenceID  string   `json:"preference_id,omitempty"`
	Revision      int64    `json:"revision,omitempty"`
	Scope         string   `json:"scope,omitempty"`
	Source        string   `json:"source,omitempty"`
	MissingFields []string `json:"missing_fields,omitempty"`
}

func (d PreferenceDecision) BriefingLine() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Preference %q: %s (%s)", d.Topic, d.Disposition, d.Reason)
	if d.Value != "" {
		fmt.Fprintf(&b, " %q", d.Value)
	}
	if d.PreferenceID != "" {
		fmt.Fprintf(&b, " [%q %q rev %d]", d.Scope, d.PreferenceID, d.Revision)
	}
	if d.Source != "" {
		fmt.Fprintf(&b, " Source: %q", d.Source)
	}
	if len(d.MissingFields) > 0 {
		fmt.Fprintf(&b, " Missing context: %s", strings.Join(d.MissingFields, ", "))
	}
	return b.String()
}

func (r *TaskAdviceResult) AttachPreference(q PreferenceQuery, d PreferenceDecision) error {
	material, err := json.Marshal(struct {
		Advice   string
		Query    PreferenceQuery
		Decision PreferenceDecision
	}{r.ContextFingerprint, q, d})
	if err != nil {
		return err
	}
	digest := sha256.Sum256(material)
	r.ContextFingerprint = hex.EncodeToString(digest[:])
	r.Preference = &d
	r.Content = d.BriefingLine() + "\n\n" + r.Content
	r.ContentBytes = len(r.Content)
	return nil
}

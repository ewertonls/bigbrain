package protocol

// EvidenceReadResult is the original scoped observation used by synthesis.
// Legacy memories may have no origin, observation time, or check receipt.
type EvidenceReadResult struct {
	ID              string        `json:"id"`
	Scope           string        `json:"scope"`
	Kind            string        `json:"kind"`
	Text            string        `json:"text"`
	Source          string        `json:"source"`
	Status          string        `json:"status"`
	Origin          string        `json:"origin,omitempty"`
	EvidenceGroupID string        `json:"evidence_group_id,omitempty"`
	ObservedAt      string        `json:"observed_at,omitempty"`
	CheckReceipt    *CheckReceipt `json:"check_receipt,omitempty"`
	Invalidation    *Invalidation `json:"invalidation,omitempty"`
}

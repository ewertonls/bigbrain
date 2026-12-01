package protocol

// TransferResults describes only uses in Scope of one exact knowledge revision.
// Applications counts stable applied decisions. Each outcome or usefulness
// counter counts distinct episodes in that category. An episode can have
// different results from different executions, so the categories can overlap.
type TransferResults struct {
	Scope           string `json:"scope"`
	State           string `json:"state"`
	Applications    int    `json:"applications"`
	Episodes        int    `json:"episodes"`
	VerifiedSuccess int    `json:"verified_success"`
	VerifiedFailure int    `json:"verified_failure"`
	VerifiedPartial int    `json:"verified_partial"`
	Helpful         int    `json:"helpful"`
	Neutral         int    `json:"neutral"`
	Harmful         int    `json:"harmful"`
}

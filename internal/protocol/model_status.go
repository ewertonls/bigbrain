package protocol

type ModelStatusRequest struct {
	Scope string `json:"scope"`
}

func (r ModelStatusRequest) Validate() error { return validateScope(r.Scope) }

// Source identifies the selection. PathSource identifies its directory or
// environment override. IdentitySource identifies the release metadata.
type ModelIdentity struct {
	Source         string `json:"source"`
	IdentitySource string `json:"identity_source,omitempty"`
	PathSource     string `json:"path_source,omitempty"`
	ID             string `json:"id,omitempty"`
	Repo           string `json:"repo,omitempty"`
	Revision       string `json:"revision,omitempty"`
	Path           string `json:"path,omitempty"`
	Format         string `json:"format,omitempty"`
}

type ModelConfiguration struct {
	Model           ModelIdentity `json:"model"`
	ModelsDirectory string        `json:"models_directory"`
	DirectorySource string        `json:"directory_source"`
	MinCosine       *float64      `json:"min_cosine"`
	CutoffSource    string        `json:"cutoff_source"`
	VectorEnabled   bool          `json:"vector_enabled"`
	VectorSource    string        `json:"vector_source"`
	State           string        `json:"state"`
	Problem         string        `json:"problem,omitempty"`
}

type ActiveModel struct {
	ModelConfiguration
	Ready    bool   `json:"ready"`
	Fallback string `json:"fallback,omitempty"`
}

package protocol

//flame:enum
type ModelRole string

const (
	RoleUtility   ModelRole = "utility"
	RoleEmbedding ModelRole = "embedding"
)

type GetModelRoleRequest struct {
	Role ModelRole `json:"role"`
}

type RoleModel struct {
	Role    ModelRole     `json:"role"`
	Version string        `json:"version"`
	Model   *SessionModel `json:"model" wire:"nullable"`
}

type ListModelsRequest struct {
	PageQuery
	Provider   string `json:"provider"`
	Capability string `json:"capability,omitempty"`
	Search     string `json:"search,omitempty"`
}
type ModelInfo struct {
	Provider          string            `json:"provider"`
	Model             string            `json:"model"`
	Name              string            `json:"name"`
	Enabled           bool              `json:"enabled"`
	Default           bool              `json:"default"`
	Deprecated        bool              `json:"deprecated"`
	KnowledgeCutoff   string            `json:"knowledgeCutoff,omitempty"`
	Capabilities      ModelCapabilities `json:"capabilities"`
	Limits            TokenLimits       `json:"limits"`
	Pricing           []PriceBand       `json:"pricing"`
	Options           map[string]any    `json:"options"`
	UnavailableReason string            `json:"unavailableReason,omitempty"`
}

// The three token maxima are independent bounds.
type TokenLimits struct {
	Context        string   `json:"context,omitempty"`
	MaxInput       string   `json:"maxInput,omitempty"`
	MaxOutput      string   `json:"maxOutput,omitempty"`
	TemperatureMin *float64 `json:"temperatureMin,omitzero"`
	TemperatureMax *float64 `json:"temperatureMax,omitzero"`
}

//flame:enum
type Modality string

const (
	ModalityText  Modality = "text"
	ModalityImage Modality = "image"
	ModalityAudio Modality = "audio"
	ModalityVideo Modality = "video"
	ModalityPDF   Modality = "pdf"
)

type ModelCapabilities struct {
	Input         []Modality `json:"input"`
	Output        []Modality `json:"output"`
	Reasoning     bool       `json:"reasoning"`
	Efforts       []string   `json:"efforts"`
	DefaultEffort string     `json:"defaultEffort,omitempty"`
	Tools         bool       `json:"tools"`
	Structured    bool       `json:"structured"`
}
type PriceBand struct {
	AboveInput string `json:"aboveInput"`
	Currency   string `json:"currency"`
	Input      string `json:"input,omitempty"`
	Output     string `json:"output,omitempty"`
	CacheRead  string `json:"cacheRead,omitempty"`
	CacheWrite string `json:"cacheWrite,omitempty"`
}

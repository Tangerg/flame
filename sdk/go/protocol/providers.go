package protocol

import flamemodel "github.com/Tangerg/flame/sdk/go/model"

type ListProvidersRequest struct {
	PageQuery
	Provider string `json:"provider,omitempty"`
	Enabled  *bool  `json:"enabled,omitzero"`
}

// TestProviderRequest tests the saved connection. A given base URL or credential
// takes the place of the saved one for this test and is not saved.
type TestProviderRequest struct {
	Provider   string             `json:"provider"`
	Version    string             `json:"version"`
	Model      string             `json:"model,omitempty"`
	BaseURL    PatchValue[string] `json:"baseUrl,omitzero"`
	Credential *SecretEdit        `json:"credential,omitzero"`
}

//flame:enum
type ProviderEndpoint string

const (
	EndpointFixed        ProviderEndpoint = "fixed"
	EndpointConfigurable ProviderEndpoint = "configurable"
	EndpointRequired     ProviderEndpoint = "required"
)

type Provider struct {
	ID         string      `json:"id"`
	Version    string      `json:"version"`
	Name       string      `json:"name"`
	Enabled    bool        `json:"enabled"`
	BaseURL    *string     `json:"baseUrl,omitzero"`
	Credential SecretState `json:"credential"`
	// ConnectionSource says who set the base URL and the credential. It is absent
	// when there is neither.
	ConnectionSource ProviderConnectionSource `json:"connectionSource,omitzero"`
	Configured       bool                     `json:"configured"`
	Profile          *ProviderProfile         `json:"profile" wire:"nullable"`
}

type ProviderProfile struct {
	Source                Source                     `json:"source"`
	Endpoint              ProviderEndpoint           `json:"endpoint"`
	EndpointPolicy        *flamemodel.EndpointPolicy `json:"endpointPolicy,omitzero"`
	InteractiveOnly       bool                       `json:"interactiveOnly,omitzero"`
	CredentialRequired    bool                       `json:"credentialRequired"`
	EmbeddingCapable      bool                       `json:"embeddingCapable"`
	DefaultEmbeddingModel *string                    `json:"defaultEmbeddingModel,omitzero"`
}

//flame:enum
type ProviderConnectionSource string

const (
	ProviderConnectionSaved ProviderConnectionSource = "saved"
	// ProviderConnectionManaged is a saved one whose credential is a managed secret.
	ProviderConnectionManaged ProviderConnectionSource = "managed"
	// ProviderConnectionLaunch comes from the configuration the Runtime was started
	// with. A saved one takes its place until that is removed.
	ProviderConnectionLaunch ProviderConnectionSource = "launch"
)

type UpdateProviderRequest struct {
	Provider   string             `json:"provider"`
	Version    string             `json:"version"`
	Enabled    *bool              `json:"enabled,omitzero"`
	BaseURL    PatchValue[string] `json:"baseUrl,omitzero"`
	Credential *SecretEdit        `json:"credential,omitzero"`
}

//flame:enum
type SecretOperation string

const (
	SecretSet       SecretOperation = "set"
	SecretReference SecretOperation = "reference"
	SecretClear     SecretOperation = "clear"
)

type SecretEdit struct {
	SecretID string          `json:"secretId,omitzero"`
	Op       SecretOperation `json:"op"`
	Value    *string         `json:"value,omitzero"`
}
type SecretState struct {
	Configured bool `json:"configured"`
}

//flame:enum
type ProbeState string

const (
	ProbeReachable          ProbeState = "reachable"
	ProbeNotConfigured      ProbeState = "notConfigured"
	ProbeInvalidCredentials ProbeState = "invalidCredentials"
	ProbeUnsupported        ProbeState = "unsupported"
	ProbeNotEntitled        ProbeState = "notEntitled"
	ProbeQuotaExhausted     ProbeState = "quotaExhausted"
	ProbeTimedOut           ProbeState = "timedOut"
	ProbeFailed             ProbeState = "failed"
)

// Probe says how a test of a provider's connection ended.
type Probe struct {
	State ProbeState `json:"state"`
}

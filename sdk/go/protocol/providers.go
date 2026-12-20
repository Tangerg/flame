package protocol

import (
	"time"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type ListProvidersRequest struct {
	PageQuery
	Provider string `json:"provider,omitempty"`
	Enabled  *bool  `json:"enabled,omitzero"`
}
type TestProviderRequest struct {
	Provider string `json:"provider"`
	Version  string `json:"version"`
	Model    string `json:"model,omitempty"`
}

//flame:enum
type ProviderEndpoint string

const (
	EndpointFixed        ProviderEndpoint = "fixed"
	EndpointConfigurable ProviderEndpoint = "configurable"
	EndpointRequired     ProviderEndpoint = "required"
)

type Provider struct {
	ID                    string                     `json:"id"`
	Version               string                     `json:"version"`
	Name                  string                     `json:"name"`
	Source                Source                     `json:"source"`
	Enabled               bool                       `json:"enabled"`
	BaseURL               *string                    `json:"baseUrl,omitzero"`
	Endpoint              ProviderEndpoint           `json:"endpoint"`
	EndpointPolicy        *flamemodel.EndpointPolicy `json:"endpointPolicy,omitzero"`
	Credential            SecretState                `json:"credential"`
	CredentialSource      ProviderKeySource          `json:"credentialSource,omitzero"`
	CredentialRequired    bool                       `json:"credentialRequired"`
	Configured            bool                       `json:"configured"`
	EmbeddingCapable      bool                       `json:"embeddingCapable"`
	DefaultEmbeddingModel *string                    `json:"defaultEmbeddingModel,omitzero"`
}

//flame:enum
type ProviderKeySource string

const (
	ProviderKeySourceStored  ProviderKeySource = "stored"
	ProviderKeySourceEnv     ProviderKeySource = "env"
	ProviderKeySourceManaged ProviderKeySource = "managed"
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
	Op       SecretOperation `json:"op"`
	Value    *string         `json:"value,omitzero"`
	SecretID string          `json:"secretId,omitempty"`
}
type SecretState struct {
	Configured bool       `json:"configured"`
	Version    string     `json:"version,omitempty"`
	ChangedAt  *time.Time `json:"changedAt,omitzero"`
}

//flame:enum
type ProbeState string

const (
	ProbeReachable          ProbeState = "reachable"
	ProbeNotConfigured      ProbeState = "notConfigured"
	ProbeInvalidCredentials ProbeState = "invalidCredentials"
	ProbeTimedOut           ProbeState = "timedOut"
	ProbeFailed             ProbeState = "failed"
	ProbeUnknown            ProbeState = "unknown"
)

type Probe struct {
	Target       Ref          `json:"target"`
	State        ProbeState   `json:"state"`
	CheckedAt    time.Time    `json:"checkedAt"`
	LatencyMS    *int64       `json:"latencyMs,omitzero"`
	Capabilities []string     `json:"capabilities"`
	Problem      *FailureData `json:"problem,omitzero"`
}

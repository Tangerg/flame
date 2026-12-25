package models

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type ProviderAuthenticationPolicy uint8

const (
	ProviderAPIKeyRequired ProviderAuthenticationPolicy = iota + 1
	ProviderAPIKeyOptional
)

func (p ProviderAuthenticationPolicy) valid() bool {
	return p == ProviderAPIKeyRequired || p == ProviderAPIKeyOptional
}

type ProviderEndpointPolicy uint8

const (
	ProviderEndpointOptional ProviderEndpointPolicy = iota + 1
	ProviderEndpointRequired
)

func (p ProviderEndpointPolicy) valid() bool {
	return p == ProviderEndpointOptional || p == ProviderEndpointRequired
}

type ProviderModelSource uint8

const (
	ProviderModelsBundled ProviderModelSource = iota + 1
	ProviderModelsEndpoint
)

func (s ProviderModelSource) valid() bool {
	return s == ProviderModelsBundled || s == ProviderModelsEndpoint
}

type embeddingCapabilityKind uint8

const (
	embeddingUnsupported embeddingCapabilityKind = iota + 1
	embeddingSupportedWithoutDefault
	embeddingSupportedWithDefault
)

type EmbeddingCapability struct {
	kind         embeddingCapabilityKind
	defaultModel flamemodel.ModelIdentity
}

func NoEmbeddingCapability() EmbeddingCapability {
	return EmbeddingCapability{kind: embeddingUnsupported}
}

func EmbeddingCapabilityWithoutDefault() EmbeddingCapability {
	return EmbeddingCapability{kind: embeddingSupportedWithoutDefault}
}

func EmbeddingCapabilityWithDefault(model string) (EmbeddingCapability, error) {
	identity, err := flamemodel.NewModelIdentity(model)
	if err != nil {
		return EmbeddingCapability{}, fmt.Errorf("models: default embedding model: %w", err)
	}
	return EmbeddingCapability{kind: embeddingSupportedWithDefault, defaultModel: identity}, nil
}

func (c EmbeddingCapability) valid() bool {
	switch c.kind {
	case embeddingUnsupported, embeddingSupportedWithoutDefault:
		return c.defaultModel.String() == ""
	case embeddingSupportedWithDefault:
		_, err := flamemodel.NewModelIdentity(c.defaultModel.String())
		return err == nil
	default:
		return false
	}
}

func (c EmbeddingCapability) Supported() bool {
	return c.kind == embeddingSupportedWithoutDefault || c.kind == embeddingSupportedWithDefault
}

func (c EmbeddingCapability) DefaultModel() (string, bool) {
	if c.kind != embeddingSupportedWithDefault {
		return "", false
	}
	return c.defaultModel.String(), true
}

type ProviderMetadata struct {
	id             flamemodel.ProviderIdentity
	authentication ProviderAuthenticationPolicy
	endpoint       ProviderEndpointPolicy
	models         ProviderModelSource
	embedding      EmbeddingCapability
}

func NewProviderMetadata(id string, authentication ProviderAuthenticationPolicy, endpoint ProviderEndpointPolicy, models ProviderModelSource, embedding EmbeddingCapability) (ProviderMetadata, error) {
	identity, err := flamemodel.NewProviderIdentity(id)
	if err != nil {
		return ProviderMetadata{}, fmt.Errorf("models: provider identity: %w", err)
	}
	if !authentication.valid() {
		return ProviderMetadata{}, fmt.Errorf("models: provider %q has an invalid authentication policy", id)
	}
	if !endpoint.valid() {
		return ProviderMetadata{}, fmt.Errorf("models: provider %q has an invalid endpoint policy", id)
	}
	if !models.valid() {
		return ProviderMetadata{}, fmt.Errorf("models: provider %q has an invalid model source", id)
	}
	if !embedding.valid() {
		return ProviderMetadata{}, fmt.Errorf("models: provider %q has an invalid embedding capability", id)
	}
	return ProviderMetadata{id: identity, authentication: authentication, endpoint: endpoint, models: models, embedding: embedding}, nil
}

func (p ProviderMetadata) ID() string { return p.id.String() }

func (p ProviderMetadata) RequiresAPIKey() bool {
	return p.authentication == ProviderAPIKeyRequired
}

func (p ProviderMetadata) RequiresConfiguredEndpoint() bool {
	return p.endpoint == ProviderEndpointRequired
}

func (p ProviderMetadata) DiscoversModelsAtEndpoint() bool {
	return p.models == ProviderModelsEndpoint
}

func (p ProviderMetadata) Embedding() EmbeddingCapability { return p.embedding }

func (profile ProviderProfile) configurationSatisfied(entry provider.Provider) bool {
	return profile.missingConfiguration(entry) == nil
}

func (profile ProviderProfile) missingConfiguration(entry provider.Provider) error {
	if _, configured := entry.BaseURL(); !configured && profile.Metadata.RequiresConfiguredEndpoint() {
		return ErrProviderBaseURLRequired
	}
	if _, err := entry.KeyFor(profile.Implementation); err != nil {
		return ErrProviderUnconfigured
	}
	if _, configured := entry.Credential(); !configured && profile.Metadata.RequiresAPIKey() {
		return ErrProviderUnconfigured
	}
	return nil
}

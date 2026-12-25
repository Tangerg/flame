package models

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	"github.com/Tangerg/scope/models/catalog"
	"github.com/samber/lo"
)

const defaultProviderProbeTimeout = 10 * time.Second

type providerCatalog interface {
	// A nil profile is a known identity without a usable implementation.
	Profiles(context.Context, string) (map[string]*ProviderProfile, error)
	CheckSource(context.Context, string, extension.ContributionSource) error
}

type ProviderProfile struct {
	Implementation provider.Implementation
	Metadata       ProviderMetadata
	Endpoint       flamemodel.EndpointPolicy
	Models         []catalog.Model
}

var (
	ErrProviderContract        = errors.New("models: provider violated the selected model contract")
	ErrProviderUnsupported     = errors.New("models: provider is unsupported")
	ErrProviderBaseURLRequired = errors.New("models: provider base URL is required")
	ErrProviderUnconfigured    = errors.New("models: provider is not configured")
	ErrProviderUpdateRequired  = errors.New("models: provider update has no changes")
	ErrEmbeddingUnsupported    = errors.New("models: provider does not support embeddings")
)

type providerProber interface {
	Probe(ctx context.Context, source extension.ContributionSource, entry provider.Provider) error
}

type ProviderModelLister interface {
	ListModels(ctx context.Context, source extension.ContributionSource, entry provider.Provider) ([]string, error)
}

type ChatModelValidator interface {
	ValidateChatModel(ctx context.Context, selection flamemodel.Selection) error
}

type embeddingModelValidator interface {
	ValidateEmbeddingModel(ctx context.Context, selection flamemodel.Selection) error
}

type Coordinator struct {
	providers    ProviderRegistry
	catalog      providerCatalog
	prober       providerProber
	lister       ProviderModelLister
	probeTimeout time.Duration

	utilityRole      RoleStore
	utilityValidator ChatModelValidator

	embeddingRole      RoleStore
	embeddingValidator embeddingModelValidator
	invalidations      invalidation.Publish
}

type Config struct {
	Providers    ProviderRegistry
	Catalog      providerCatalog
	Prober       providerProber
	Lister       ProviderModelLister
	ProbeTimeout time.Duration

	UtilityRole      RoleStore
	UtilityValidator ChatModelValidator

	EmbeddingRole      RoleStore
	EmbeddingValidator embeddingModelValidator

	Invalidations invalidation.Publish
}

func New(cfg Config) (*Coordinator, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{"providers", cfg.Providers},
		{"catalog", cfg.Catalog},
		{"prober", cfg.Prober},
		{"lister", cfg.Lister},
		{"utility role", cfg.UtilityRole},
		{"utility validator", cfg.UtilityValidator},
		{"embedding role", cfg.EmbeddingRole},
		{"embedding validator", cfg.EmbeddingValidator},
		{"invalidations", cfg.Invalidations},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("models: %s is required", required.name)
		}
	}
	if cfg.ProbeTimeout <= 0 {
		cfg.ProbeTimeout = defaultProviderProbeTimeout
	}
	return &Coordinator{
		providers:          cfg.Providers,
		catalog:            cfg.Catalog,
		prober:             cfg.Prober,
		lister:             cfg.Lister,
		probeTimeout:       cfg.ProbeTimeout,
		utilityRole:        cfg.UtilityRole,
		utilityValidator:   cfg.UtilityValidator,
		embeddingRole:      cfg.EmbeddingRole,
		embeddingValidator: cfg.EmbeddingValidator,
		invalidations:      cfg.Invalidations,
	}, nil
}

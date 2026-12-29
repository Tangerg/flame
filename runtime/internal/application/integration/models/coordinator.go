package models

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/dependency"
)

const providerProbeTimeout = 10 * time.Second

var (
	ErrProviderUnsupported    = errors.New("models: provider is unsupported")
	ErrProviderUpdateRequired = errors.New("models: provider update has no changes")
	ErrEmbeddingUnsupported   = errors.New("models: provider does not support embeddings")
)

type Coordinator struct {
	providers       ProviderRegistry
	implementations Implementations
	utilityRole     RoleStore
	embeddingRole   RoleStore
	invalidations   invalidation.Publish
}

type Config struct {
	Providers       ProviderRegistry
	Implementations Implementations
	UtilityRole     RoleStore
	EmbeddingRole   RoleStore
	Invalidations   invalidation.Publish
}

func New(cfg Config) (*Coordinator, error) {
	if err := dependency.Require("models", dependency.Set{
		"providers":       cfg.Providers,
		"implementations": cfg.Implementations,
		"utility role":    cfg.UtilityRole,
		"embedding role":  cfg.EmbeddingRole,
		"invalidations":   cfg.Invalidations,
	}); err != nil {
		return nil, err
	}
	return &Coordinator{
		providers:       cfg.Providers,
		implementations: cfg.Implementations,
		utilityRole:     cfg.UtilityRole,
		embeddingRole:   cfg.EmbeddingRole,
		invalidations:   cfg.Invalidations,
	}, nil
}

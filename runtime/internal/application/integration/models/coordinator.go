package models

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"

	"github.com/samber/lo"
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
	for _, required := range []struct {
		name  string
		value any
	}{
		{"providers", cfg.Providers},
		{"implementations", cfg.Implementations},
		{"utility role", cfg.UtilityRole},
		{"embedding role", cfg.EmbeddingRole},
		{"invalidations", cfg.Invalidations},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("models: %s is required", required.name)
		}
	}
	return &Coordinator{
		providers:       cfg.Providers,
		implementations: cfg.Implementations,
		utilityRole:     cfg.UtilityRole,
		embeddingRole:   cfg.EmbeddingRole,
		invalidations:   cfg.Invalidations,
	}, nil
}

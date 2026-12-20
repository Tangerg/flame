package bootstrap

import (
	"context"
	"fmt"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
)

type modelEnvironment struct {
	registry          models.ProviderRegistry
	chatResolver      *modeladapter.ObservedResolver
	utilityModel      modeladapter.AuxiliaryResolver
	embeddingResolver *modeladapter.EmbeddingResolver
	liveEmbedder      *modeladapter.RoleEmbedder
	capabilities      *modeladapter.Capabilities
}

func buildModelEnvironment(ctx context.Context, cfg assemblyConfig, providers modelProviderAdapters, publish invalidation.Publish) (modelEnvironment, error) {
	registry := modeladapter.WithEnvironmentCredential(cfg.stores.Providers, cfg.environmentCredential)
	resolver, err := modeladapter.NewChatResolver(registry, providers)
	if err != nil {
		return modelEnvironment{}, err
	}
	journal, err := modeladapter.NewEndpointJournal(cfg.stores.ModelInvocations, publish)
	if err != nil {
		return modelEnvironment{}, err
	}
	chatResolver, err := modeladapter.NewObservedResolver(resolver, journal)
	if err != nil {
		return modelEnvironment{}, err
	}
	if _, _, err := cfg.stores.UtilityRole.Load(ctx); err != nil {
		return modelEnvironment{}, fmt.Errorf("runtime: load utility role: %w", err)
	}
	if _, _, err := cfg.stores.EmbeddingRole.Load(ctx); err != nil {
		return modelEnvironment{}, fmt.Errorf("runtime: load embedding role: %w", err)
	}
	embeddingResolver, err := modeladapter.NewEmbeddingResolver(registry, providers, journal)
	if err != nil {
		return modelEnvironment{}, err
	}
	liveEmbedder, err := modeladapter.NewRoleEmbedder(embeddingResolver, cfg.stores.EmbeddingRole)
	if err != nil {
		return modelEnvironment{}, err
	}

	capabilities, err := modeladapter.NewCapabilities(providers, registry)
	if err != nil {
		return modelEnvironment{}, err
	}
	return modelEnvironment{
		registry:          registry,
		chatResolver:      chatResolver,
		embeddingResolver: embeddingResolver,
		liveEmbedder:      liveEmbedder,
		capabilities:      capabilities,
	}, nil
}

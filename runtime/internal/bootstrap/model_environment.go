package bootstrap

import (
	"context"
	"fmt"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
)

type modelEnvironment struct {
	registry          models.ProviderRegistry
	chatResolver      *modeladapter.ObservedResolver
	utilityModel      modeladapter.AuxiliaryResolver
	embeddingResolver *modeladapter.EmbeddingResolver
	liveEmbedder      *modeladapter.RoleEmbedder
	callbacks         *pluginmcp.Callbacks
	capabilities      *modeladapter.Capabilities
}

func buildModelEnvironment(ctx context.Context, cfg assemblyConfig, callbacks *pluginmcp.Callbacks, providers modelProviderAdapters) (modelEnvironment, error) {
	registry := modeladapter.WithEnvironmentProvider(cfg.stores.Providers, cfg.environmentProvider)
	resolver, err := modeladapter.NewChatResolver(registry, providers)
	if err != nil {
		return modelEnvironment{}, err
	}
	chatResolver, err := modeladapter.NewObservedResolver(resolver, cfg.stores.ModelInvocations)
	if err != nil {
		return modelEnvironment{}, err
	}
	if _, _, err := cfg.stores.UtilityRole.Load(ctx); err != nil {
		return modelEnvironment{}, fmt.Errorf("runtime: load utility role: %w", err)
	}
	if _, _, err := cfg.stores.EmbeddingRole.Load(ctx); err != nil {
		return modelEnvironment{}, fmt.Errorf("runtime: load embedding role: %w", err)
	}
	embeddingResolver, err := modeladapter.NewEmbeddingResolver(registry, providers, cfg.stores.ModelInvocations)
	if err != nil {
		return modelEnvironment{}, err
	}
	liveEmbedder, err := modeladapter.NewRoleEmbedder(embeddingResolver, cfg.stores.EmbeddingRole)
	if err != nil {
		return modelEnvironment{}, err
	}

	capabilities, err := modeladapter.NewCapabilities(providers)
	if err != nil {
		return modelEnvironment{}, err
	}
	return modelEnvironment{
		registry:          registry,
		chatResolver:      chatResolver,
		embeddingResolver: embeddingResolver,
		liveEmbedder:      liveEmbedder,
		callbacks:         callbacks,
		capabilities:      capabilities,
	}, nil
}

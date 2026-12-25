package bootstrap

import (
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
)

type modelEnvironment struct {
	registry          models.ProviderRegistry
	utilityRole       models.RoleStore
	chatResolver      *modeladapter.ObservedResolver
	utilityModel      *modeladapter.UtilityWriter
	embeddingResolver *modeladapter.EmbeddingResolver
	liveEmbedder      *modeladapter.RoleEmbedder
	capabilities      *modeladapter.Capabilities
}

func buildModelEnvironment(cfg assemblyConfig, providers modelProviderAdapters, publish invalidation.Publish) (modelEnvironment, error) {
	registry := modeladapter.WithLaunchConnections(cfg.stores.Providers, cfg.connections)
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
		utilityRole:       modeladapter.WithLaunchModel(cfg.stores.UtilityRole, cfg.utilityModel),
		chatResolver:      chatResolver,
		embeddingResolver: embeddingResolver,
		liveEmbedder:      liveEmbedder,
		capabilities:      capabilities,
	}, nil
}

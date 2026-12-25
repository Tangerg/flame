package bootstrap

import (
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
)

type modelEnvironment struct {
	registry          models.ProviderRegistry
	utilityRole       models.RoleStore
	chats             *modeladapter.ChatResolver
	journaledChats    *modeladapter.JournaledResolver
	utilityModel      *modeladapter.UtilityWriter
	embeddingResolver *modeladapter.EmbeddingResolver
	liveEmbedder      *modeladapter.RoleEmbedder
	capabilities      *modeladapter.Capabilities
}

func buildModelEnvironment(cfg assemblyConfig, providers modelProviderAdapters, publish invalidation.Publish) (modelEnvironment, error) {
	registry := modeladapter.WithLaunchConnections(cfg.stores.Providers, cfg.connections)
	chats, err := modeladapter.NewChatResolver(registry, providers)
	if err != nil {
		return modelEnvironment{}, err
	}
	journal, err := modeladapter.NewCallJournal(cfg.stores.ModelCalls, publish)
	if err != nil {
		return modelEnvironment{}, err
	}
	journaledChats, err := modeladapter.NewJournaledResolver(chats, journal)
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
		chats:             chats,
		journaledChats:    journaledChats,
		embeddingResolver: embeddingResolver,
		liveEmbedder:      liveEmbedder,
		capabilities:      capabilities,
	}, nil
}

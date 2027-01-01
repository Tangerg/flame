package bootstrap

import (
	"fmt"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
)

// modelProviders are the providers that serve every model of a Runtime.
type modelProviders interface {
	models.Implementations
	modeladapter.ChatModels
	modeladapter.EmbeddingModels
}

type modelEnvironment struct {
	coordinator  *models.Coordinator
	chatModels   modeladapter.ChatModels
	chats        *modeladapter.JournaledChats
	embedder     *modeladapter.Embedder
	utilityRole  models.RoleStore
	utilityModel *modeladapter.UtilityWriter
}

func buildModelEnvironment(cfg assemblyConfig, registry models.ProviderRegistry, providers modelProviders, publish invalidation.Publish) (modelEnvironment, error) {
	journal, err := modeladapter.NewCallJournal(cfg.stores.ModelCalls, publish)
	if err != nil {
		return modelEnvironment{}, err
	}
	chats, err := modeladapter.NewJournaledChats(providers, journal)
	if err != nil {
		return modelEnvironment{}, err
	}
	embedder, err := modeladapter.NewEmbedder(cfg.stores.EmbeddingRole, providers, journal)
	if err != nil {
		return modelEnvironment{}, err
	}
	utilityRole := modeladapter.WithLaunchModel(cfg.stores.UtilityRole, cfg.utilityModel)
	coordinator, err := models.New(models.Config{
		Providers: registry, Implementations: providers,
		UtilityRole: utilityRole, EmbeddingRole: cfg.stores.EmbeddingRole, Invalidations: publish,
	})
	if err != nil {
		return modelEnvironment{}, fmt.Errorf("runtime: construct model coordinator: %w", err)
	}
	return modelEnvironment{coordinator: coordinator, chatModels: providers, chats: chats, embedder: embedder, utilityRole: utilityRole}, nil
}

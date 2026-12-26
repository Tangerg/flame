package pluginservices

import (
	"context"
	"errors"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
)

func EmbeddingRoleImplementation(embed func(context.Context, []string) (pluginsdk.TextEmbeddings, error)) (frame.Implementation, error) {
	return pluginsdk.TextEmbeddingImplementation(func(ctx context.Context, texts []string) (pluginsdk.TextEmbeddings, error) {
		embeddings, err := embed(ctx, texts)
		if errors.Is(err, modeladapter.ErrNoEmbeddingModel) {
			err = &frame.Refusal{Code: pluginsdk.ModelRoleUnconfigured, Message: err.Error()}
		}
		return embeddings, err
	})
}

package pluginservices

import (
	"context"
	"errors"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	frame "github.com/Tangerg/frame/sdk/go"
)

func EmbeddingRoleImplementation(resolve func(context.Context) (*modeladapter.Embedder, bool, error)) (frame.Implementation, error) {
	if resolve == nil {
		return frame.Implementation{}, errors.New("embedding call: role resolver is required")
	}
	return pluginsdk.TextEmbeddingImplementation(func(ctx context.Context, texts []string) (result pluginsdk.TextEmbeddings, returned error) {
		model, configured, err := resolve(ctx)
		if err != nil {
			return pluginsdk.TextEmbeddings{}, err
		}
		if !configured {
			return pluginsdk.TextEmbeddings{}, &frame.Refusal{Code: pluginsdk.ModelRoleUnconfigured, Message: "embedding call: role is not configured"}
		}
		defer func() { returned = errors.Join(returned, model.Close(ctx)) }()
		vectors, err := model.Embed(ctx, texts)
		return pluginsdk.TextEmbeddings{Space: model.ID(), Vectors: vectors}, err
	})
}

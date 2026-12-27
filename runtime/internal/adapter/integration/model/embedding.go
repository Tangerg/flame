package model

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	"github.com/Tangerg/scope/core/embedding"
	corevector "github.com/Tangerg/scope/core/vector"
	otelembedding "github.com/Tangerg/scope/otel/embedding"
	"github.com/samber/lo"
)

// ErrNoEmbeddingModel reports that the user has chosen no model for embeddings.
var ErrNoEmbeddingModel = errors.New("model: no embedding model is chosen")

// EmbeddingModels are the embedding models of the installed providers.
type EmbeddingModels interface {
	// ResolveEmbedding reads what is published about a model. Whether its provider
	// can be reached is up to each call.
	ResolveEmbedding(context.Context, flamemodel.Selection) (Embedding, error)
}

// Embedding is a selected embedding model with what its provider publishes about
// it.
type Embedding struct {
	Profile modelprovider.Profile
	// Exchange answers a request with its vectors and names their space.
	Exchange func(context.Context, *embedding.Request) (*embedding.Response, string, error)
}

type roleSource interface {
	Read(context.Context) (modelref.RoleSetting, error)
}

// Embedder embeds texts with the model that the user has chosen for it.
type Embedder struct {
	role    roleSource
	models  EmbeddingModels
	journal *CallJournal
}

func NewEmbedder(role roleSource, models EmbeddingModels, journal *CallJournal) (*Embedder, error) {
	if lo.IsNil(role) || lo.IsNil(models) || journal == nil {
		return nil, errors.New("model: embedding role, models and call journal are required")
	}
	return &Embedder{role: role, models: models, journal: journal}, nil
}

func (e *Embedder) Embed(ctx context.Context, texts []string) (pluginsdk.TextEmbeddings, error) {
	role, err := e.role.Read(ctx)
	if err != nil {
		return pluginsdk.TextEmbeddings{}, fmt.Errorf("model: read embedding role: %w", err)
	}
	selection := role.Selection
	if !selection.Configured() {
		return pluginsdk.TextEmbeddings{}, ErrNoEmbeddingModel
	}
	chosen, err := e.models.ResolveEmbedding(ctx, selection)
	if err != nil {
		return pluginsdk.TextEmbeddings{}, err
	}
	request, err := embedding.NewRequest(texts)
	if err != nil {
		return pluginsdk.TextEmbeddings{}, err
	}
	request.Options.Model = selection.Model()
	sent, err := modelcall.EmbeddingRequest(request)
	if err != nil {
		return pluginsdk.TextEmbeddings{}, err
	}
	telemetry, err := otelembedding.NewMiddleware(otelembedding.MiddlewareConfig{Provider: selection.Provider()})
	if err != nil {
		return pluginsdk.TextEmbeddings{}, err
	}
	calls := journaledModel{journal: e.journal, use: flamemodel.Utility, selection: selection, profile: chosen.Profile}
	call, err := calls.begin(ctx, sent)
	if err != nil {
		return pluginsdk.TextEmbeddings{}, err
	}
	answered, embeddings, err := chosen.embed(ctx, request, telemetry)
	if err := calls.end(ctx, call, answered, nil, err); err != nil {
		return pluginsdk.TextEmbeddings{}, err
	}
	return embeddings, nil
}

func (e Embedding) embed(
	ctx context.Context,
	request *embedding.Request,
	telemetry otelembedding.Middleware,
) (*modelcall.Response, pluginsdk.TextEmbeddings, error) {
	// The provider names the vector space alongside Scope's response.
	var space string
	exchange := embedding.ModelFunc(func(ctx context.Context, request *embedding.Request) (response *embedding.Response, err error) {
		response, space, err = e.Exchange(ctx, request.Clone())
		if err == nil {
			err = response.ValidateFor(request)
		}
		return response, err
	})
	response, err := telemetry.Call(exchange).Call(ctx, request)
	if response == nil {
		return nil, pluginsdk.TextEmbeddings{}, err
	}
	answered, captureErr := modelcall.EmbeddingResponse(response)
	if captureErr != nil {
		return nil, pluginsdk.TextEmbeddings{}, errors.Join(err, captureErr)
	}
	if err != nil {
		return &answered, pluginsdk.TextEmbeddings{}, err
	}
	vectors, err := projectEmbeddingVectors(response)
	return &answered, pluginsdk.TextEmbeddings{Space: space, Vectors: vectors}, err
}

func projectEmbeddingVectors(response *embedding.Response) ([][]float32, error) {
	vectors := make([][]float32, len(response.Outputs))
	for index, output := range response.Outputs {
		vector := make(corevector.Coordinates[float32], len(output.Embedding))
		for component, value := range output.Embedding {
			vector[component] = float32(value)
		}
		if err := vector.Validate(); err != nil {
			return nil, fmt.Errorf("model: embedding output %d exceeds float32 range: %w", index, err)
		}
		vectors[index] = vector
	}
	return vectors, nil
}

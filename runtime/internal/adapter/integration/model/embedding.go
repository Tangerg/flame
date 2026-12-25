package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	"github.com/Tangerg/scope/core/embedding"
	corevector "github.com/Tangerg/scope/core/vector"
	"github.com/samber/lo"
)

// Construction is uncached so credential generations do not accumulate for the
// process lifetime.
type EmbeddingResolver struct {
	providers credentialLookup
	clients   embeddingFactory
	journal   *CallJournal
}

type embeddingFactory interface {
	OpenEmbedding(context.Context, flamemodel.Selection, provider.Provider) (ResolvedEmbedding, error)
}

func NewEmbeddingResolver(providers credentialLookup, clients embeddingFactory, journal *CallJournal) (*EmbeddingResolver, error) {
	if lo.IsNil(providers) || lo.IsNil(clients) {
		return nil, errors.New("model: embedding provider credentials and installed adapter are required")
	}
	if journal == nil {
		return nil, errors.New("model: embedding call journal is required")
	}
	return &EmbeddingResolver{providers: providers, clients: clients, journal: journal}, nil
}

func (e *EmbeddingResolver) Resolve(ctx context.Context, selection flamemodel.Selection) (*Embedder, error) {
	if err := selection.ValidateExact(); err != nil {
		return nil, fmt.Errorf("model: embedding selection: %w", err)
	}
	connection, err := resolveConnection(ctx, e.providers, selection)
	if err != nil {
		return nil, err
	}
	resolved, err := e.clients.OpenEmbedding(ctx, selection, connection)
	if err != nil {
		return nil, err
	}
	return &Embedder{
		id: resolved.space, model: resolved.model, close: resolved.close,
		calls: journaledModel{journal: e.journal, use: flamemodel.Utility, selection: selection, pricing: resolved.pricing},
	}, nil
}

func (e *EmbeddingResolver) ValidateEmbeddingModel(ctx context.Context, selection flamemodel.Selection) error {
	return validateByOpening(ctx, selection, e.Resolve)
}

type Embedder struct {
	id    string
	model embedding.Model
	calls journaledModel
	close func(context.Context) error
}

func (e *Embedder) ID() string { return e.id }

func (e *Embedder) Close(ctx context.Context) error { return e.close(ctx) }

func (e *Embedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	request, err := embedding.NewRequest(texts)
	if err != nil {
		return nil, err
	}
	request.Options.Model = e.calls.selection.Model()
	sent, err := modelcall.EmbeddingRequest(request)
	if err != nil {
		return nil, err
	}
	call, err := e.calls.begin(ctx, sent)
	if err != nil {
		return nil, err
	}
	answered, vectors, err := e.ask(ctx, request)
	if err := e.calls.end(ctx, call, answered, nil, err); err != nil {
		return nil, err
	}
	return vectors, nil
}

func (e *Embedder) ask(ctx context.Context, request *embedding.Request) (*modelcall.Response, [][]float32, error) {
	response, err := e.model.Call(ctx, request.Clone())
	if response == nil {
		return nil, nil, cmp.Or(err, errors.New("model: embedding returned no response"))
	}
	answered, captureErr := modelcall.EmbeddingResponse(response)
	if captureErr != nil {
		return nil, nil, errors.Join(err, captureErr)
	}
	if err == nil {
		err = response.ValidateFor(request)
	}
	if err != nil {
		return &answered, nil, err
	}
	vectors, err := projectEmbeddingVectors(response)
	return &answered, vectors, err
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

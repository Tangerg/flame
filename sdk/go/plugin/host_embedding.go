package plugin

import (
	"context"
	"errors"
	"math"
	"slices"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/google/uuid"
)

// ModelRoleUnconfigured refuses an embedding while the user has chosen no model
// for them.
const ModelRoleUnconfigured = "model_role_unconfigured"

// TextEmbeddings are vectors of one space. Vectors of different spaces cannot be
// compared.
type TextEmbeddings struct {
	Space   string      `json:"space"`
	Vectors [][]float32 `json:"vectors"`
}

var textEmbeddingMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[[]string, TextEmbeddings], frame.MethodConfig{Name: "flame.model/embed-texts.v2", Kind: frame.Command, Target: extension.ScopeCall, Description: "Embed texts with the user's embedding model and name the vector space they are in."})

func TextEmbeddingMethod() (frame.TypedMethod[[]string, TextEmbeddings], error) {
	return textEmbeddingMethod()
}

// EmbedTexts embeds texts with the user's embedding model.
func EmbedTexts(ctx context.Context, host frame.Service, texts []string) (TextEmbeddings, error) {
	if len(texts) == 0 {
		return TextEmbeddings{}, errors.New("embedding call: texts are required")
	}
	method, err := TextEmbeddingMethod()
	if err != nil {
		return TextEmbeddings{}, err
	}
	vectors, err := method.Command(ctx, host, uuid.NewString(), slices.Clone(texts))
	if err != nil {
		return TextEmbeddings{}, err
	}
	if err := validateTextEmbeddings(texts, vectors); err != nil {
		return TextEmbeddings{}, err
	}
	return vectors, nil
}

func TextEmbeddingImplementation(embed func(context.Context, []string) (TextEmbeddings, error)) (frame.Implementation, error) {
	if embed == nil {
		return frame.Implementation{}, errors.New("embedding call: model owner is required")
	}
	method, err := TextEmbeddingMethod()
	if err != nil {
		return frame.Implementation{}, err
	}
	return method.ImplementCommand(func(ctx context.Context, id string, texts []string) (TextEmbeddings, error) {
		if len(texts) == 0 {
			return TextEmbeddings{}, errors.New("embedding call: texts are required")
		}
		ctx, err := ownModelCallContext(ctx, id)
		if err != nil {
			return TextEmbeddings{}, err
		}
		vectors, err := embed(ctx, texts)
		if err != nil {
			return TextEmbeddings{}, err
		}
		if err := validateTextEmbeddings(texts, vectors); err != nil {
			return TextEmbeddings{}, err
		}
		return vectors, nil
	})
}

func validateTextEmbeddings(texts []string, result TextEmbeddings) error {
	if result.Space == "" {
		return errors.New("embedding call: vector space is required")
	}
	vectors := result.Vectors
	if len(vectors) != len(texts) || len(vectors) == 0 || len(vectors[0]) == 0 {
		return errors.New("embedding call: vectors differ from the admitted texts")
	}
	for _, vector := range vectors {
		if len(vector) != len(vectors[0]) {
			return errors.New("embedding call: vector dimensions differ")
		}
		for _, value := range vector {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return errors.New("embedding call: vector values must be finite")
			}
		}
	}
	return nil
}

package plugin

import (
	"context"
	"errors"
	"math"
	"slices"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type TextEmbeddings struct {
	Space   string      `json:"space"`
	Vectors [][]float32 `json:"vectors"`
}

var textEmbeddingMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[[]string, TextEmbeddings], frame.MethodConfig{Name: "flame.model/embed-texts.v2", Kind: frame.Command, Target: extension.ScopeCall, Description: "Embed texts and identify the vector space captured by this exchange."})

func TextEmbeddingMethod() (frame.TypedMethod[[]string, TextEmbeddings], error) {
	return textEmbeddingMethod()
}

func CallTextEmbedding(ctx context.Context, host frame.Service, id string, texts []string) (TextEmbeddings, error) {
	if len(texts) == 0 {
		return TextEmbeddings{}, errors.New("embedding call: texts are required")
	}
	method, err := TextEmbeddingMethod()
	if err != nil {
		return TextEmbeddings{}, err
	}
	vectors, err := method.Command(ctx, host, id, slices.Clone(texts))
	if err != nil {
		return TextEmbeddings{}, err
	}
	if err := validateTextEmbeddings(texts, vectors); err != nil {
		return TextEmbeddings{}, err
	}
	return vectors, nil
}

func TextEmbeddingImplementation(call func(context.Context, string, []string) (TextEmbeddings, error)) (frame.Implementation, error) {
	if call == nil {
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
		if parent, found := framecall.InvocationFrom(ctx); found && parent.ID == id {
			return TextEmbeddings{}, errors.New("embedding call: independent invocation requires a distinct identity")
		}
		ctx, err := modelCallContext(ctx, id)
		if err != nil {
			return TextEmbeddings{}, err
		}
		vectors, err := call(ctx, id, texts)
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

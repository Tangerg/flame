package pluginservices

import (
	"context"
	"errors"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

// MemoryServices grants one memory call a bounded model and embedder. A nil
// collaborator refuses its member.
func MemoryServices(model chat.Model, embed *modeladapter.Embedder) ([]frame.Implementation, error) {
	if model != nil && lo.IsNil(model) {
		return nil, errors.New("memory: model collaborator cannot be typed nil")
	}
	admission := newExternalCallLedger("memory", memorycontract.MaxModelCalls)
	completion, err := pluginsdk.ModelCallImplementation(func(ctx context.Context, id string, request chat.Request) (*chat.Response, error) {
		if lo.IsNil(model) || !admitsAuxiliaryText(request, memoryModelBudget) {
			return nil, &frame.Refusal{Code: refusalModelEnvelope, Message: "memory: model envelope refused"}
		}
		input, err := framevalue.EncodeJSON(request)
		if err != nil {
			return nil, err
		}
		if err := admission.admit(id, externalModelCall, input); err != nil {
			return nil, err
		}
		return model.Call(ctx, request.Clone())
	})
	if err != nil {
		return nil, err
	}
	embedding, err := pluginsdk.TextEmbeddingImplementation(func(ctx context.Context, id string, texts []string) (pluginsdk.TextEmbeddings, error) {
		input, err := framevalue.EncodeJSON(texts)
		if err != nil {
			return pluginsdk.TextEmbeddings{}, err
		}
		if embed == nil || len(texts) > memorycontract.MaxEmbeddingTexts || int64(len(input.Bytes())) > memorycontract.MaxEmbeddingInputBytes {
			return pluginsdk.TextEmbeddings{}, &frame.Refusal{Code: refusalEmbeddingEnvelope, Message: "memory: embedding envelope refused"}
		}
		if err := admission.admit(id, externalEmbeddingCall, input); err != nil {
			return pluginsdk.TextEmbeddings{}, err
		}
		vectors, err := embed.Embed(ctx, texts)
		return pluginsdk.TextEmbeddings{Space: embed.ID(), Vectors: vectors}, err
	})
	if err != nil {
		return nil, err
	}
	return []frame.Implementation{completion, embedding}, nil
}

var memoryModelBudget = modeladapter.AuxiliaryBudget{MaxOutputTokens: memorycontract.MaxModelOutputTokens, MaxInputBytes: memorycontract.MaxModelInputBytes}

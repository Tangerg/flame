package main

import (
	"context"
	"strings"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/Tangerg/scope/models/google"
	anthropicprotocol "github.com/Tangerg/scope/models/protocol/anthropic"
	openaiprotocol "github.com/Tangerg/scope/models/protocol/openai"
)

type Provider string

const (
	// IAM-only vendors (amazonbedrock, vertexai) are intentionally absent: they do not
	// fit the API-key model.
	providerAnthropic   Provider = "anthropic"
	providerOpenAI      Provider = "openai"
	providerMoonshot    Provider = "moonshot"
	providerDeepSeek    Provider = "deepseek"
	providerAlibaba     Provider = "alibaba"
	providerAzureOpenAI Provider = "azureopenai"
	providerFireworks   Provider = "fireworks"
	providerGoogle      Provider = "google"
	providerGroq        Provider = "groq"
	providerHuggingface Provider = "huggingface"
	providerMinimax     Provider = "minimax"
	providerMistral     Provider = "mistral"
	providerOpenRouter  Provider = "openrouter"
	providerPerplexity  Provider = "perplexity"
	providerTogether    Provider = "together"
	providerXAI         Provider = "xai"
	providerXiaomi      Provider = "xiaomi"
	providerZhipu       Provider = "zhipu"

	providerOpenAICompatible    Provider = "openai-compatible"
	providerAnthropicCompatible Provider = "anthropic-compatible"
)

type inputTokenCounter interface {
	CountInputTokens(context.Context, *chat.Request) (int64, error)
}

// bundledProvider describes a provider whose models are the published ones.
func bundledProvider[Client chat.Streamer](id Provider, endpoint flamemodel.EndpointPolicy, defaultModel string, open build[Client]) adapter.Definition {
	return newProfile(modelprovider.Profile{ID: string(id), Endpoint: endpoint, ModelSource: modelprovider.BundledModels, DefaultModel: defaultModel}, open)
}

type endpointSupply uint8

const (
	providerEndpoint endpointSupply = iota
	userEndpoint
)

// endpointProvider describes a provider whose endpoint decides which models exist.
func endpointProvider[Client chat.Streamer](id Provider, endpoint flamemodel.EndpointPolicy, supply endpointSupply, open build[Client]) adapter.Definition {
	return newProfile(modelprovider.Profile{ID: string(id), Endpoint: endpoint, EndpointRequired: supply == userEndpoint, ModelSource: modelprovider.EndpointModels}, open)
}

func newProfile[Client chat.Streamer](metadata modelprovider.Profile, open build[Client]) adapter.Definition {
	var client Client
	_, metadata.TokenCounting = any(client).(inputTokenCounter)
	metadata.Authentication = modelprovider.KeyRequired
	metadata.Models = append([]catalog.Model{}, catalog.Models(metadata.ID)...)
	return adapter.Definition{Profile: metadata, ToolMedia: toolMedia(client), Chat: func(ctx context.Context, to adapter.Client, _ chat.Options) (chat.Streamer, error) {
		client, err := open(ctx, to)
		return client, notSent(err)
	}}.WithChatProbe()
}

func toolMedia(client chat.Streamer) func(model string) bool {
	switch client.(type) {
	case *anthropicprotocol.Messages, *openaiprotocol.Responses:
		return func(string) bool { return true }
	case *google.Chat:
		// Gemini 3 was the first to take media in the response of a function.
		return func(model string) bool {
			return strings.HasPrefix(model, "gemini-") && !strings.HasPrefix(model, "gemini-2.")
		}
	default:
		return nil
	}
}

func withEmbedding[Client embedding.Model](d adapter.Definition, defaultModel string, open build[Client]) adapter.Definition {
	return d.WithEmbedding(defaultModel, func(ctx context.Context, to adapter.Client) (embedding.Model, error) {
		client, err := open(ctx, to)
		return client, notSent(err)
	})
}

// notSent marks what kept a client from being built, so nothing reached a provider.
func notSent(err error) error {
	if err == nil {
		return nil
	}
	return &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
}

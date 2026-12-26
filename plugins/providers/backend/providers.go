package main

import (
	"context"
	"fmt"
	"slices"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/Tangerg/scope/models/catalog"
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

type providerProfile struct {
	metadata  modelprovider.Profile
	chat      build[chat.Streamer]
	embedding build[embedding.Model]
}

type inputTokenCounter interface {
	CountInputTokens(context.Context, *chat.Request) (int64, error)
}

// bundledProvider describes a provider whose models are the published ones.
func bundledProvider[Client chat.Streamer](id Provider, endpoint flamemodel.EndpointPolicy, defaultModel string, open build[Client]) providerProfile {
	return newProfile(modelprovider.Profile{ID: string(id), Endpoint: endpoint, ModelSource: modelprovider.BundledModels, DefaultModel: defaultModel}, open)
}

type endpointSupply uint8

const (
	providerEndpoint endpointSupply = iota
	userEndpoint
)

// endpointProvider describes a provider whose endpoint decides which models exist.
func endpointProvider[Client chat.Streamer](id Provider, endpoint flamemodel.EndpointPolicy, supply endpointSupply, open build[Client]) providerProfile {
	return newProfile(modelprovider.Profile{ID: string(id), Endpoint: endpoint, EndpointRequired: supply == userEndpoint, ModelSource: modelprovider.EndpointModels}, open)
}

func newProfile[Client chat.Streamer](metadata modelprovider.Profile, open build[Client]) providerProfile {
	var client Client
	_, metadata.TokenCounting = any(client).(inputTokenCounter)
	metadata.Authentication = modelprovider.KeyRequired
	metadata.Models = append([]catalog.Model{}, catalog.Models(metadata.ID)...)
	return providerProfile{metadata: metadata, chat: func(ctx context.Context, to target) (chat.Streamer, error) {
		client, err := open(ctx, to)
		return client, notSent(err)
	}}
}

func (p providerProfile) withEmbedding[Client embedding.Model](defaultModel string, open build[Client]) providerProfile {
	p.metadata.Embedding = &modelprovider.EmbeddingProfile{DefaultModel: defaultModel}
	p.embedding = func(ctx context.Context, to target) (embedding.Model, error) {
		client, err := open(ctx, to)
		return client, notSent(err)
	}
	return p
}

// notSent marks what kept a client from being built, so nothing reached a provider.
func notSent(err error) error {
	if err == nil {
		return nil
	}
	return &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
}

type providerCatalog struct{ profiles []providerProfile }

func mustProviderCatalog(profiles ...providerProfile) providerCatalog {
	seen := make(map[string]bool, len(profiles))
	for _, p := range profiles {
		if err := p.metadata.Validate(); err != nil {
			panic(fmt.Errorf("model provider: %s: %w", p.metadata.ID, err))
		}
		if seen[p.metadata.ID] {
			panic("model provider: repeated profile " + p.metadata.ID)
		}
		seen[p.metadata.ID] = true
	}
	return providerCatalog{profiles: profiles}
}

func (c providerCatalog) lookup(id string) (providerProfile, bool) {
	i := slices.IndexFunc(c.profiles, func(p providerProfile) bool { return p.metadata.ID == id })
	if i < 0 {
		return providerProfile{}, false
	}
	return c.profiles[i], true
}

func (c providerCatalog) published(ids []string) []modelprovider.Profile {
	result := make([]modelprovider.Profile, 0, min(len(ids), len(c.profiles)))
	for _, p := range c.profiles {
		if slices.Contains(ids, p.metadata.ID) {
			result = append(result, p.metadata)
		}
	}
	return result
}

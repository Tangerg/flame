package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/modelprovider"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/alibaba"
	"github.com/Tangerg/scope/models/anthropic"
	"github.com/Tangerg/scope/models/azureopenai"
	"github.com/Tangerg/scope/models/deepseek"
	"github.com/Tangerg/scope/models/fireworks"
	"github.com/Tangerg/scope/models/google"
	"github.com/Tangerg/scope/models/groq"
	"github.com/Tangerg/scope/models/huggingface"
	"github.com/Tangerg/scope/models/minimax"
	"github.com/Tangerg/scope/models/mistral"
	"github.com/Tangerg/scope/models/moonshot"
	"github.com/Tangerg/scope/models/openai"
	"github.com/Tangerg/scope/models/openrouter"
	"github.com/Tangerg/scope/models/perplexity"
	anthropicprotocol "github.com/Tangerg/scope/models/protocol/anthropic"
	openaiprotocol "github.com/Tangerg/scope/models/protocol/openai"
	"github.com/Tangerg/scope/models/together"
	"github.com/Tangerg/scope/models/xai"
	"github.com/Tangerg/scope/models/xiaomi"
	"github.com/Tangerg/scope/models/zhipu"
)

const (
	defaultAnthropicModel = "claude-opus-5"
	defaultOpenAIModel    = "gpt-5.6-sol"
)

type clientSpec struct {
	profile    providerProfile
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

func (s clientSpec) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprintf(state, "clientSpec{Provider:%q, CredentialPresent:%t, EndpointPresent:%t}",
		s.profile.metadata.ID, s.apiKey != "", s.baseURL != "")
}

func newClientSpec(connection modelprovider.Connection) (clientSpec, error) {
	if err := connection.Validate(); err != nil {
		return clientSpec{}, err
	}
	profile, ok := providers.lookup(Provider(connection.Provider))
	if !ok {
		return clientSpec{}, errors.New("model provider: unsupported provider")
	}
	if profile.metadata.Authentication == modelprovider.KeyRequired && connection.APIKey == "" {
		return clientSpec{}, errors.New("model provider: API key is required")
	}
	if err := profile.metadata.Endpoint.ValidateOverride(connection.BaseURL); err != nil {
		return clientSpec{}, err
	}
	if profile.metadata.EndpointRequired && connection.BaseURL == "" {
		return clientSpec{}, errors.New("model provider: endpoint is required")
	}
	return clientSpec{
		profile: profile, apiKey: connection.APIKey, baseURL: connection.BaseURL, httpClient: newModelHTTPClient(),
	}, nil
}

type buildFunc func(context.Context, clientSpec, chat.Options) (chat.Model, error)

const (
	gatewayRoot  = "https://gateway.example/model-service"
	gatewayV1    = gatewayRoot + "/v1"
	azureAPIPath = "/openai/v1"
	azureGateway = "https://resource.openai.azure.com" + azureAPIPath
)

var (
	anthropicMount = flamemodel.EndpointPolicy{Example: gatewayRoot, AppendsPath: "/v1"}
	googleMount    = flamemodel.EndpointPolicy{Example: gatewayRoot, AppendsPath: "/v1beta"}
	apiMount       = flamemodel.EndpointPolicy{Example: gatewayV1}
	azureMount     = flamemodel.EndpointPolicy{Example: azureGateway, RequiredSuffix: azureAPIPath}
)

var providers = mustProviderCatalog(
	bundledProvider(providerAnthropic, anthropicMount, defaultAnthropicModel, buildAnthropicModel),
	bundledProvider(providerOpenAI, apiMount, defaultOpenAIModel, buildOpenAIResponsesModel).
		withEmbedding(defaultOpenAIEmbeddingModel, buildOpenAIEmbeddingModel),
	bundledProvider(providerGoogle, googleMount, google.ModelGemini36Flash, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return google.NewChat(ctx, google.ChatConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient})
	}).withEmbedding(google.ModelGeminiEmbedding2, buildGoogleEmbeddingModel),

	bundledProvider(providerMoonshot, apiMount, moonshot.ModelK3, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return moonshot.NewChatCompletions(ctx, moonshot.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerDeepSeek, apiMount, deepseek.ModelFlash, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return deepseek.NewChatCompletions(ctx, deepseek.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerAlibaba, apiMount, alibaba.ModelQwen37Plus, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return alibaba.NewChatCompletions(ctx, alibaba.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}).withEmbedding(alibaba.ModelEmbeddingV4, buildAlibabaEmbeddingModel),
	bundledProvider(providerFireworks, apiMount, fireworks.ModelGPTOSS120B, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return fireworks.NewChatCompletions(ctx, fireworks.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerGroq, apiMount, groq.ModelGPTOSS20B, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return groq.NewChatCompletions(ctx, groq.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerHuggingface, apiMount, huggingface.ModelGPTOSS120B, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return huggingface.NewChatCompletions(ctx, huggingface.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerMinimax, apiMount, minimax.ModelM3, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return minimax.NewChatCompletions(ctx, minimax.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerMistral, apiMount, mistral.ModelSmall, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return mistral.NewChat(ctx, mistral.ChatConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient})
	}).withEmbedding(mistral.ModelEmbed, buildMistralEmbeddingModel),
	bundledProvider(providerOpenRouter, apiMount, openrouter.ModelAuto, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return openrouter.NewChatCompletions(ctx, openrouter.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	endpointProvider(providerPerplexity, apiMount, providerEndpoint, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return perplexity.NewResponses(ctx, perplexity.ResponsesConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerTogether, apiMount, together.ModelGPTOSS120B, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return together.NewChatCompletions(ctx, together.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerXAI, apiMount, xai.ModelGrok45, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return xai.NewChatCompletions(ctx, xai.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerXiaomi, apiMount, xiaomi.ModelV25Pro, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return xiaomi.NewChatCompletions(ctx, xiaomi.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}),
	bundledProvider(providerZhipu, apiMount, zhipu.ModelGLM52, func(ctx context.Context, s clientSpec, o chat.Options) (chat.Model, error) {
		return zhipu.NewChatCompletions(ctx, zhipu.ChatCompletionsConfig{APIKey: s.apiKey, DefaultOptions: o, BaseURL: s.baseURL, HTTPClient: s.httpClient, MaxRetries: singleAttempt()})
	}).withEmbedding(zhipu.ModelEmbedding3, buildZhipuEmbeddingModel),

	// Azure: the base URL is the complete per-resource /openai/v1 endpoint;
	// the model id is a deployment name. Both are user-supplied.
	endpointProvider(providerAzureOpenAI, azureMount, userEndpoint, buildAzureOpenAIModel).
		withEmbedding("", buildAzureOpenAIEmbeddingModel),

	endpointProvider(providerOpenAICompatible, apiMount, userEndpoint, buildOpenAICompatibleModel),
	endpointProvider(providerAnthropicCompatible, anthropicMount, userEndpoint, buildAnthropicCompatibleModel),
)

type anthropicRequestFields struct {
	CacheControl anthropicCacheControl `json:"cache_control"`
}

type anthropicCacheControl struct {
	Type string `json:"type"`
}

const anthropicEphemeralCache = "ephemeral"

func buildAnthropicModel(ctx context.Context, spec clientSpec, opts chat.Options) (chat.Model, error) {
	var defaults chat.Options
	if err := defaults.Extensions.Set(anthropicprotocol.RequestExtensionKey, anthropicRequestFields{
		CacheControl: anthropicCacheControl{Type: anthropicEphemeralCache},
	}); err != nil {
		return nil, err
	}
	options, err := defaults.Resolve(opts)
	if err != nil {
		return nil, err
	}
	return anthropic.NewMessages(ctx, anthropic.MessagesConfig{
		APIKey:         spec.apiKey,
		DefaultOptions: options,
		BaseURL:        spec.baseURL,
		HTTPClient:     spec.httpClient,
		MaxRetries:     singleAttempt(),
	})
}

func buildAnthropicCompatibleModel(ctx context.Context, spec clientSpec, opts chat.Options) (chat.Model, error) {
	return anthropicprotocol.NewMessages(ctx, anthropicprotocol.MessagesConfig{
		APIKey:         spec.apiKey,
		DefaultOptions: opts,
		BaseURL:        spec.baseURL,
		HTTPClient:     spec.httpClient,
		MaxRetries:     singleAttempt(),
	}, anthropicprotocol.Dialect{
		Provider:         string(providerAnthropicCompatible),
		Revision:         anthropicprotocol.MessagesRevision20230601,
		APIKeyScheme:     anthropicprotocol.APIKeySchemeBearer,
		SupportsSampling: true,
		NativeJSONSchema: true,
	})
}

// One attempt per request so every provider attempt reaches Flame's endpoint
// observation and accounting instead of an SDK retry.
func singleAttempt() *int { return new(0) }

func buildOpenAIResponsesModel(ctx context.Context, spec clientSpec, opts chat.Options) (chat.Model, error) {
	return openai.NewResponses(ctx, openai.ChatModelConfig{
		APIKey:         spec.apiKey,
		DefaultOptions: opts,
		BaseURL:        spec.baseURL,
		HTTPClient:     spec.httpClient,
		MaxRetries:     singleAttempt(),
	})
}

func buildAzureOpenAIModel(ctx context.Context, spec clientSpec, opts chat.Options) (chat.Model, error) {
	return azureopenai.NewChatCompletions(ctx, azureopenai.ChatCompletionsConfig{
		Config:         azureopenai.Config{APIKey: spec.apiKey, BaseURL: spec.baseURL, HTTPClient: spec.httpClient},
		DefaultOptions: opts, MaxRetries: singleAttempt(),
	})
}

func buildOpenAICompatibleModel(ctx context.Context, spec clientSpec, opts chat.Options) (chat.Model, error) {
	return openaiprotocol.NewChatCompletions(ctx, openaiprotocol.ChatModelConfig{
		APIKey:         spec.apiKey,
		DefaultOptions: opts,
		BaseURL:        spec.baseURL,
		HTTPClient:     spec.httpClient,
		MaxRetries:     singleAttempt(),
	}, openaiprotocol.DialectConfig{
		Provider:        string(providerOpenAICompatible),
		TokenLimitField: openaiprotocol.TokenLimitMaxCompletionTokens,
		PrepareRequest:  openaiprotocol.RequestStreamUsage,
	})
}

func (s clientSpec) openChat(ctx context.Context, modelID string) (chat.Model, error) {
	identity, err := flamemodel.NewModelIdentity(modelID)
	if err != nil {
		return nil, err
	}
	return s.profile.chatBuilder(ctx, s, chat.Options{Model: identity.String()})
}

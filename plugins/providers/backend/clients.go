package main

import (
	"context"
	"net/http"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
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
	defaultAnthropicModel       = "claude-opus-5"
	defaultOpenAIModel          = "gpt-5.6-sol"
	defaultOpenAIEmbeddingModel = "text-embedding-3-small"
)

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

func providers(deployments azureDeployments) (adapter.Catalog, error) {
	definitions := []adapter.Definition{
		bundledProvider(providerAnthropic, anthropicMount, defaultAnthropicModel, buildAnthropic),
		withEmbedding(bundledProvider(providerOpenAI, apiMount, defaultOpenAIModel, once(openai.NewResponses)), defaultOpenAIEmbeddingModel, once(openai.NewEmbeddingModel)),
		withEmbedding(bundledProvider(providerGoogle, googleMount, google.ModelGemini36Flash, plain(google.NewChat)), google.ModelGeminiEmbedding2, plain(google.NewEmbeddingModel)),
		bundledProvider(providerMoonshot, apiMount, moonshot.ModelK3, once(moonshot.NewChatCompletions)),
		bundledProvider(providerDeepSeek, apiMount, deepseek.ModelFlash, once(deepseek.NewChatCompletions)),
		withEmbedding(bundledProvider(providerAlibaba, apiMount, alibaba.ModelQwen37Plus, once(alibaba.NewChatCompletions)), alibaba.ModelEmbeddingV4, once(alibaba.NewEmbeddingModel)),
		bundledProvider(providerFireworks, apiMount, fireworks.ModelGLM53, once(fireworks.NewChatCompletions)),
		bundledProvider(providerGroq, apiMount, groq.ModelGPTOSS20B, once(groq.NewChatCompletions)),
		bundledProvider(providerHuggingface, apiMount, huggingface.ModelGPTOSS120B, once(huggingface.NewChatCompletions)),
		bundledProvider(providerMinimax, apiMount, minimax.ModelM3, once(minimax.NewChatCompletions)),
		withEmbedding(bundledProvider(providerMistral, apiMount, mistral.ModelSmall, plain(mistral.NewChat)), mistral.ModelEmbed, plain(mistral.NewEmbeddingModel)),
		bundledProvider(providerOpenRouter, apiMount, openrouter.ModelAuto, buildOpenRouter),
		endpointProvider(providerPerplexity, apiMount, providerEndpoint, once(perplexity.NewResponses)),
		bundledProvider(providerTogether, apiMount, together.ModelGLM53, once(together.NewChatCompletions)),
		bundledProvider(providerXAI, apiMount, xai.ModelGrok45, once(xai.NewChatCompletions)),
		bundledProvider(providerXiaomi, apiMount, xiaomi.ModelV26Pro, once(xiaomi.NewChatCompletions)),
		withEmbedding(bundledProvider(providerZhipu, apiMount, zhipu.ModelGLM54, once(zhipu.NewChatCompletions)), zhipu.ModelEmbedding3, once(zhipu.NewEmbeddingModel)),

		// Azure: the base URL is the complete per-resource /openai/v1 endpoint;
		// the model id is a deployment name. Both are user-supplied.
		withEmbedding(endpointProvider(providerAzureOpenAI, azureMount, userEndpoint, buildAzureOpenAI), "", buildAzureOpenAIEmbedding),

		endpointProvider(providerOpenAICompatible, apiMount, userEndpoint, buildOpenAICompatible),
		endpointProvider(providerAnthropicCompatible, anthropicMount, userEndpoint, buildAnthropicCompatible),
	}
	for i, d := range definitions {
		if d.Profile.ID == string(providerAzureOpenAI) {
			definitions[i].Discover = func(_ context.Context, client adapter.Client) ([]string, error) {
				return deployments.forEndpoint(client.BaseURL)
			}
		}
	}
	return adapter.NewCatalog(definitions...)
}

type build[Client any] func(context.Context, adapter.Client) (Client, error)

// singleAttempt keeps a provider library from repeating a request, so that every
// attempt reaches Flame's records and accounting.
func singleAttempt() *int { return new(0) }

// once builds the clients of a library that repeats requests unless told not to.
func once[Client, Options any, Config ~struct {
	APIKey         string
	DefaultOptions Options
	BaseURL        string
	HTTPClient     *http.Client
	MaxRetries     *int
}](construct func(context.Context, Config) (Client, error)) build[Client] {
	return func(ctx context.Context, to adapter.Client) (Client, error) {
		return construct(ctx, Config{APIKey: to.APIKey, BaseURL: to.BaseURL, HTTPClient: to.HTTPClient, MaxRetries: singleAttempt()})
	}
}

// plain builds the clients of a library that never repeats a request.
func plain[Client, Options any, Config ~struct {
	APIKey         string
	DefaultOptions Options
	BaseURL        string
	HTTPClient     *http.Client
}](construct func(context.Context, Config) (Client, error)) build[Client] {
	return func(ctx context.Context, to adapter.Client) (Client, error) {
		return construct(ctx, Config{APIKey: to.APIKey, BaseURL: to.BaseURL, HTTPClient: to.HTTPClient})
	}
}

type anthropicRequestFields struct {
	CacheControl anthropicCacheControl `json:"cache_control"`
}

type anthropicCacheControl struct {
	Type string `json:"type"`
}

const anthropicEphemeralCache = "ephemeral"

func buildAnthropic(ctx context.Context, to adapter.Client) (*anthropicprotocol.Messages, error) {
	var defaults chat.Options
	if err := defaults.Extensions.Set(anthropicprotocol.RequestExtensionKey, anthropicRequestFields{
		CacheControl: anthropicCacheControl{Type: anthropicEphemeralCache},
	}); err != nil {
		return nil, err
	}
	return anthropic.NewMessages(ctx, anthropic.MessagesConfig{
		APIKey: to.APIKey, DefaultOptions: defaults, BaseURL: to.BaseURL, HTTPClient: to.HTTPClient, MaxRetries: singleAttempt(),
	})
}

func buildAnthropicCompatible(ctx context.Context, to adapter.Client) (*anthropicprotocol.Messages, error) {
	return anthropicprotocol.NewMessages(ctx, anthropicprotocol.MessagesConfig{
		APIKey: to.APIKey, BaseURL: to.BaseURL, HTTPClient: to.HTTPClient, MaxRetries: singleAttempt(),
	}, anthropicprotocol.Dialect{
		Provider:         string(providerAnthropicCompatible),
		Revision:         anthropicprotocol.MessagesRevision20230601,
		APIKeyScheme:     anthropicprotocol.APIKeySchemeBearer,
		SupportsSampling: true,
		NativeJSONSchema: true,
	})
}

func buildOpenRouter(ctx context.Context, to adapter.Client) (*chat.StreamModel, error) {
	return openrouter.NewChatCompletions(ctx, openrouter.ChatCompletionsConfig{
		APIKey: to.APIKey, BaseURL: to.BaseURL, HTTPClient: to.HTTPClient, MaxRetries: singleAttempt(),
	})
}

func buildAzureOpenAI(ctx context.Context, to adapter.Client) (*openaiprotocol.ChatCompletions, error) {
	return azureopenai.NewChatCompletions(ctx, azureopenai.ChatCompletionsConfig{Config: azureConfig(to), MaxRetries: singleAttempt()})
}

func buildAzureOpenAIEmbedding(ctx context.Context, to adapter.Client) (*openaiprotocol.EmbeddingModel, error) {
	return azureopenai.NewEmbeddingModel(ctx, azureopenai.EmbeddingModelConfig{Config: azureConfig(to), MaxRetries: singleAttempt()})
}

func azureConfig(t adapter.Client) azureopenai.Config {
	return azureopenai.Config{APIKey: t.APIKey, BaseURL: t.BaseURL, HTTPClient: t.HTTPClient}
}

func buildOpenAICompatible(ctx context.Context, to adapter.Client) (*openaiprotocol.ChatCompletions, error) {
	return openaiprotocol.NewChatCompletions(ctx, openaiprotocol.ChatModelConfig{
		APIKey: to.APIKey, BaseURL: to.BaseURL, HTTPClient: to.HTTPClient, MaxRetries: singleAttempt(),
	}, openaiprotocol.DialectConfig{
		Provider:           string(providerOpenAICompatible),
		TokenLimitField:    openaiprotocol.TokenLimitMaxCompletionTokens,
		RequestStreamUsage: true,
	})
}

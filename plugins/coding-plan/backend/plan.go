package main

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"time"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/httpguard"
	"github.com/Tangerg/scope/httpguard/restapi"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/Tangerg/scope/models/protocol/openai"
)

func codingModel(id, name string, efforts ...string) catalog.Model {
	return catalog.Model{
		ID: id, DisplayName: name, ToolCall: true,
		Reasoning: catalog.Reasoning{Supported: true, Levels: efforts},
		Modalities: catalog.Modalities{
			Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText},
		},
	}
}

func imageModel(id, name string, efforts ...string) catalog.Model {
	m := codingModel(id, name, efforts...)
	m.Modalities.Input = append(m.Modalities.Input, catalog.ModalityImage)
	return m
}

func planProfile(id, endpoint string, primary catalog.Model, others ...catalog.Model) modelprovider.Profile {
	return modelprovider.Profile{
		ID: id, Authentication: modelprovider.KeyRequired,
		Endpoint:        flamemodel.EndpointPolicy{FixedURL: endpoint},
		InteractiveOnly: true, CatalogOnly: true, ModelSource: modelprovider.BundledModels,
		DefaultModel: primary.ID, Models: append([]catalog.Model{primary}, others...),
	}
}

func chatDialect(limit openai.TokenLimitField) openai.DialectConfig {
	return openai.DialectConfig{
		TokenLimitField:    limit,
		RequestStreamUsage: true,
		Reasoning: openai.TextReasoningConfig{
			Fields: []openai.TextReasoningField{openai.TextReasoningContent},
			Replay: openai.TextReasoningReplayAlways,
		},
		DisableRawRequestExtension: true,
	}
}

func plan(id, endpoint string, base openai.DialectConfig, primary catalog.Model, others ...catalog.Model) adapter.Definition {
	profile := planProfile(id, endpoint, primary, others...)
	return adapter.Definition{
		Profile: profile,
		Chat: func(ctx context.Context, client adapter.Client, opts chat.Options) (chat.Streamer, error) {
			dialect := base
			dialect.Provider = client.Provider
			return openai.NewChatCompletions(ctx, openai.ChatModelConfig{
				APIKey: client.APIKey, BaseURL: client.BaseURL, HTTPClient: client.HTTPClient,
				Headers:        http.Header{"User-Agent": {"Flame"}},
				DefaultOptions: opts, MaxRetries: new(0),
			}, dialect)
		},
	}
}

func readPlan(ctx context.Context, client adapter.Client, baseURL, path string, result any) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	api, err := restapi.New(ctx, httpguard.Config{
		BaseURL: baseURL, HTTPClient: client.HTTPClient, RejectRedirects: true,
	})
	if err != nil {
		return err
	}
	req := api.R().SetContext(ctx).SetAuthToken(client.APIKey).SetHeader("User-Agent", "Flame")
	body, _, err := restapi.Read(req, http.MethodGet, path, 1<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, result)
}

package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"slices"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/protocol/openai"
)

func (a *accounts) chatGPT() adapter.Definition {
	return adapter.Definition{
		Profile: modelprovider.Profile{
			ID: "chatgpt", Authentication: modelprovider.KeyRequired, InteractiveOnly: true,
			Endpoint:    flamemodel.EndpointPolicy{FixedURL: openAIResource},
			ModelSource: modelprovider.EndpointModels,
		},
		KeyPrefixes: []string{sessionPrefix},
		Discover:    a.models,
		Verify: func(ctx context.Context, client adapter.Client) error {
			_, err := a.models(ctx, client)
			return err
		},
		Chat:      a.responses,
		ToolMedia: func(string) bool { return true },
	}
}

func (a *accounts) models(ctx context.Context, client adapter.Client) ([]string, error) {
	access, err := a.access(ctx, client.APIKey)
	if err != nil {
		return nil, err
	}
	client.APIKey = access
	var result struct {
		Models []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
		} `json:"models"`
	}
	if err := readPlan(ctx, client, openAIResource, "/models", &result); err != nil {
		return nil, err
	}
	var models []string
	for _, m := range result.Models {
		if m.Visibility != "list" {
			continue
		}
		if _, err := flamemodel.NewIdentity(m.Slug); err != nil {
			return nil, errors.New("chatgpt: invalid model slug")
		}
		models = append(models, m.Slug)
	}
	if len(models) == 0 {
		return nil, modelprovider.NotEntitled
	}
	return models, nil
}

func (a *accounts) responses(ctx context.Context, client adapter.Client, opts chat.Options) (chat.Streamer, error) {
	httpClient := *client.HTTPClient
	httpClient.Transport = planTransport(func(r *http.Request) (*http.Response, error) {
		if r.Body == nil {
			return nil, errors.New("chatgpt: missing request body")
		}
		defer r.Body.Close()
		if r.Method != http.MethodPost || r.URL.String() != openAIResource+"/responses" {
			return nil, errors.New("chatgpt: unsupported endpoint")
		}
		body, err := planResponseBody(r.Body, opts.Model)
		if err != nil {
			return nil, err
		}
		// Direct callers can supply a model that was never listed. Check the
		// captured account, including when a waiting run resumes.
		models, err := a.models(r.Context(), client)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(models, opts.Model) {
			return nil, errors.New("chatgpt: model unavailable for this account")
		}
		token, err := a.access(r.Context(), client.APIKey)
		if err != nil {
			return nil, err
		}
		request := r.Clone(r.Context())
		request.Body = io.NopCloser(bytes.NewReader(body))
		request.ContentLength = int64(len(body))
		request.GetBody = nil
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := client.HTTPClient.Transport.RoundTrip(request)
		if response != nil {
			response.Request = r
		}
		return response, err
	})
	model, err := openai.NewResponses(ctx, openai.ChatModelConfig{
		BaseURL: openAIResource, APIKey: client.APIKey, HTTPClient: &httpClient, DefaultOptions: opts,
		Headers: http.Header{"User-Agent": {"Flame"}}, MaxRetries: new(0),
	}, openai.ResponsesDialect{
		Provider: client.Provider, DisableRawRequestExtension: true,
		PrepareRequest: func(_ *chat.Request, target *openai.CompatibleResponsesRequest) error {
			target.Store = new(false)
			target.Include = []string{"reasoning.encrypted_content"}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	// The plan supports only streaming Responses, not the token-count API.
	return chat.NewStreamModel(model)
}

// Scope owns Responses serialization, tool replay and SSE. Its public dialect
// cannot change system roles or move function tools into developer input.
func planResponseBody(body io.Reader, model string) ([]byte, error) {
	var wire struct {
		Model  string                      `json:"model"`
		Stream bool                        `json:"stream"`
		Store  bool                        `json:"store"`
		Input  []map[string]jsontext.Value `json:"input"`
		Tools  jsontext.Value              `json:"tools,omitzero"`
		Other  map[string]jsontext.Value   `json:",inline"`
	}
	if err := json.UnmarshalRead(body, &wire); err != nil || wire.Model != model || !wire.Stream || wire.Store || len(wire.Input) == 0 {
		return nil, errors.New("chatgpt: unsupported responses request")
	}
	for _, key := range []string{"background", "conversation", "max_output_tokens", "max_tool_calls", "metadata", "moderation", "multi_agent", "previous_response_id", "prompt", "prompt_cache_retention", "safety_identifier", "temperature", "top_logprobs", "top_p", "truncation", "user"} {
		delete(wire.Other, key)
	}
	for _, item := range wire.Input {
		if string(item["role"]) == `"system"` {
			item["role"] = jsontext.Value(`"developer"`)
		}
	}
	if len(wire.Tools) > 0 {
		var tools []struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(wire.Tools, &tools); err != nil {
			return nil, errors.New("chatgpt: invalid tools")
		}
		for _, tool := range tools {
			if tool.Type != "function" {
				return nil, errors.New("chatgpt: unsupported hosted tool")
			}
		}
		if len(tools) > 0 {
			offer := map[string]jsontext.Value{"type": jsontext.Value(`"additional_tools"`), "role": jsontext.Value(`"developer"`), "tools": wire.Tools}
			wire.Input = slices.Insert(wire.Input, 0, offer)
		}
		wire.Tools = nil
	}
	return json.Marshal(wire)
}

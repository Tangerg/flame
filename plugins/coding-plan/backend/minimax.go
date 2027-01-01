package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/Tangerg/scope/models/protocol/anthropic"
)

func minimaxPlan(id, origin string) adapter.Definition {
	model := func(id, name, effort string) catalog.Model {
		m := imageModel(id, name, "low", "medium", "high", "xhigh", "max")
		m.Reasoning.DefaultLevel = effort
		return m
	}
	return adapter.Definition{
		Profile: planProfile(id, origin+"/anthropic",
			model("MiniMax-M4", "MiniMax M4", "max"),
			model("MiniMax-M3.1-Flash", "MiniMax M3.1 Flash", "max"),
			model("DeepSeek-Flash", "DeepSeek V4.1 Flash", "high"),
		),
		KeyPrefixes: []string{"sk-cp-"},
		ToolMedia:   func(string) bool { return true },
		Chat: func(ctx context.Context, client adapter.Client, opts chat.Options) (chat.Streamer, error) {
			return anthropic.NewMessages(ctx, anthropic.MessagesConfig{
				APIKey: client.APIKey, BaseURL: client.BaseURL, HTTPClient: client.HTTPClient,
				Headers:        http.Header{"User-Agent": {"Flame"}},
				DefaultOptions: opts, MaxRetries: new(0),
			}, anthropic.Dialect{
				Provider: client.Provider, Revision: anthropic.MessagesRevision20230601,
				APIKeyScheme: anthropic.APIKeySchemeXAPIKey,
			})
		},
		Verify: func(ctx context.Context, client adapter.Client) error {
			return verifyMiniMax(ctx, client, origin)
		},
	}
}

func verifyMiniMax(ctx context.Context, client adapter.Client, origin string) error {
	var result struct {
		Base struct {
			Code *int `json:"status_code"`
		} `json:"base_resp"`
		Pools []struct {
			Name   string `json:"model_name"`
			Weekly int    `json:"current_weekly_status"`
		} `json:"model_remains"`
	}
	if err := readPlan(ctx, client, origin, "/backend/account/token_plan/remains_percent", &result); err != nil {
		return err
	}
	if result.Base.Code == nil {
		return errors.New("minimax: missing subscription status")
	}
	switch *result.Base.Code {
	case 1016:
		return modelprovider.CredentialRejected
	case 1003:
		return modelprovider.NotEntitled
	case 0:
	default:
		return errors.New("minimax: unknown subscription status")
	}
	// Only the weekly window is shared by all models. M4 and DeepSeek
	// remain usable after the five-hour window is exhausted.
	if len(result.Pools) != 1 || result.Pools[0].Name != "general" {
		return errors.New("minimax: expected the shared quota pool")
	}
	switch result.Pools[0].Weekly {
	case 1, 3:
		return nil
	case 2:
		return modelprovider.QuotaExhausted
	default:
		return errors.New("minimax: invalid weekly quota status")
	}
}

package main

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/models/protocol/openai"
)

const mimoTeamPrefix = "ttp-"

func mimoPlan(id, endpoint string) adapter.Definition {
	dialect := chatDialect(openai.TokenLimitMaxCompletionTokens)
	dialect.Reasoning = openai.TextReasoningConfig{
		Fields: []openai.TextReasoningField{openai.TextReasoningContent},
		Replay: openai.TextReasoningReplayWithToolCalls,
	}
	d := plan(id, endpoint, dialect,
		imageModel("mimo-v2.6-pro", "MiMo V2.6 Pro"),
		imageModel("mimo-v2.6-flash", "MiMo V2.6 Flash"),
		imageModel("mimo-v2.6-pro-ultraspeed", "MiMo V2.6 Pro UltraSpeed"),
	)
	d.KeyPrefixes = []string{"tp-", mimoTeamPrefix}
	d.Verify = verifyMiMo
	return d
}

func verifyMiMo(ctx context.Context, client adapter.Client) error {
	if strings.HasPrefix(client.APIKey, mimoTeamPrefix) {
		return modelprovider.VerificationUnsupported
	}
	var result struct {
		Object string `json:"object"`
		Quota  struct {
			Remaining *int64 `json:"remaining_credits"`
		} `json:"quota"`
	}
	if err := readPlan(ctx, client, client.BaseURL, "/platform/token_plan", &result); err != nil {
		return err
	}
	if result.Object != "token_plan" || result.Quota.Remaining == nil || *result.Quota.Remaining < 0 {
		return errors.New("mimo: invalid token plan quota")
	}
	if *result.Quota.Remaining == 0 {
		return modelprovider.QuotaExhausted
	}
	return nil
}

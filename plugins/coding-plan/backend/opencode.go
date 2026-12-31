package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/httpguard"
	"github.com/Tangerg/scope/models/protocol/openai"
)

const goAPI = "https://opencode.ai/inference/go"

func openCodeGo() adapter.Definition {
	d := plan("opencode-go", goAPI+"/openai/v1", chatDialect(openai.TokenLimitMaxTokens),
		codingModel("glm-5.4", "GLM-5.4"),
		codingModel("glm-5.3-flash", "GLM-5.3 Flash"),
		codingModel("kimi-k3.1-pro", "Kimi K3.1 Pro"),
		codingModel("deepseek-v4.1-flash", "DeepSeek V4.1 Flash"),
		codingModel("deepseek-v4-pro", "DeepSeek V4 Pro"),
		codingModel("mimo-v2.6-pro", "MiMo V2.6 Pro"),
		codingModel("hy4", "Hy4"),
	)
	d.Verify = verifyGo
	return d
}

// The Go model list is public. Only the usage endpoint establishes that
// this workspace key is covered by a Go subscription.
func verifyGo(ctx context.Context, client adapter.Client) error {
	var result struct {
		Usage map[string]struct {
			Status string `json:"status"`
		} `json:"usage"`
	}
	if err := readPlan(ctx, client, goAPI, "/v1/usage", &result); err != nil {
		if response, ok := errors.AsType[*httpguard.ResponseError](err); ok && response.HTTPStatus() == http.StatusForbidden {
			return modelprovider.NotEntitled
		}
		return err
	}
	for _, window := range []string{"rolling", "weekly", "monthly"} {
		switch result.Usage[window].Status {
		case "ok":
		case "rate-limited":
			return modelprovider.QuotaExhausted
		default:
			return errors.New("opencode go: invalid usage window")
		}
	}
	return nil
}

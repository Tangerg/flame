package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/core/chat"
)

type planTransport func(*http.Request) (*http.Response, error)

func (f planTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// These gateways also accept metered traffic. Test is optional, so check the
// subscription at dispatch, including resumed turns and tool continuations.
func requireQuota(d adapter.Definition, check func(context.Context, adapter.Client) error) adapter.Definition {
	d.Verify = check
	build := d.Chat
	d.Chat = func(ctx context.Context, client adapter.Client, options chat.Options) (chat.Streamer, error) {
		original := client
		guard := *client.HTTPClient
		guard.Transport = planTransport(func(req *http.Request) (*http.Response, error) {
			if err := check(req.Context(), original); err != nil {
				if req.Body != nil {
					req.Body.Close()
				}
				return nil, err
			}
			return original.HTTPClient.Transport.RoundTrip(req)
		})
		client.HTTPClient = &guard
		return build(ctx, client, options)
	}
	return d
}

func synthetic() adapter.Definition {
	d := gateway("synthetic", "https://api.synthetic.new/openai/v1",
		"hf:deepseek-ai/DeepSeek-V4.1-Flash-1214", "hf:moonshotai/Kimi-K3.1-Pro",
		"hf:zai-org/GLM-5.3", "hf:zai-org/GLM-5.3-Flash", "hf:zai-org/GLM-4.7-Flash", "hf:Qwen/Qwen3.8-27B")
	return requireQuota(d, verifySynthetic)
}

func verifySynthetic(ctx context.Context, client adapter.Client) error {
	var result struct {
		Subscription *struct {
			Limit    *int64 `json:"limit"`
			Requests *int64 `json:"requests"`
		} `json:"subscription"`
	}
	if err := readPlan(ctx, client, "https://api.synthetic.new", "/v2/quotas", &result); err != nil {
		return err
	}
	s := result.Subscription
	switch {
	case s == nil:
		return modelprovider.NotEntitled
	case s.Limit == nil || s.Requests == nil || *s.Limit < 0 || *s.Requests < 0:
		return errors.New("synthetic: invalid quota")
	case *s.Requests >= *s.Limit:
		return modelprovider.QuotaExhausted
	}
	return nil
}

func nanoGPT() adapter.Definition {
	return requireQuota(gateway("nanogpt-pro", "https://api.nano-gpt.com/api/v1", "z-ai/glm-5.3"), verifyNano)
}

func verifyNano(ctx context.Context, client adapter.Client) error {
	var result struct {
		Active  *bool `json:"active"`
		Routing struct {
			Mode      string `json:"recommendedMode"`
			Available *bool  `json:"subscriptionQuotaAvailable"`
			Balance   *bool  `json:"paidSpendPolicyAllowsBalance"`
		} `json:"routing"`
	}
	if err := readPlan(ctx, client, "https://api.nano-gpt.com", "/api/subscription/v1/usage", &result); err != nil {
		return err
	}
	r := result.Routing
	switch {
	case result.Active == nil:
		return errors.New("nanogpt: missing subscription status")
	case !*result.Active:
		return modelprovider.NotEntitled
	case r.Balance == nil || r.Available == nil:
		return errors.New("nanogpt: missing billing policy")
	case *r.Balance:
		return modelprovider.CredentialRejected
	case !*r.Available:
		return modelprovider.QuotaExhausted
	case r.Mode != "subscription":
		return modelprovider.NotEntitled
	}
	return nil
}

func poe() adapter.Definition {
	d := gateway("poe", "https://api.poe.com/v1", "GPT-5.4", "Claude-Sonnet-4.6", "Claude-Opus-4.7", "Gemini-3.1-Pro")
	d.Verify = func(ctx context.Context, client adapter.Client) error {
		var result struct {
			Balance *int64 `json:"current_point_balance"`
		}
		if err := readPlan(ctx, client, "https://api.poe.com", "/usage/current_balance", &result); err != nil {
			return err
		}
		if result.Balance == nil {
			return errors.New("poe: missing point balance")
		}
		if *result.Balance <= 0 {
			return modelprovider.QuotaExhausted
		}
		return nil
	}
	return d
}

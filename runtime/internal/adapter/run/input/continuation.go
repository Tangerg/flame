package input

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"

	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

type capabilityContextKey struct{}

type capabilityPolicy struct {
	allowed []run.InterruptType
}

func WithCapabilities(ctx context.Context, allowed []run.InterruptType) context.Context {
	return context.WithValue(ctx, capabilityContextKey{}, capabilityPolicy{
		allowed: slices.Clone(allowed),
	})
}

func Request(ctx context.Context, prompt runs.Interrupt) (*toolcontract.InputRequest, error) {
	policy, ok := capabilityPolicyFrom(ctx)
	if !ok {
		return nil, errors.New("run input: Run capabilities are unavailable")
	}
	if !slices.Contains(policy.allowed, prompt.Type()) {
		return nil, fmt.Errorf("run input: %s is outside the Run capability set", prompt.Type())
	}
	body, err := encodePrompt(prompt)
	if err != nil {
		return nil, err
	}
	schema, err := jsonschema.For[resolutionPayload]()
	if err != nil {
		return nil, fmt.Errorf("run input: derive resolution schema: %w", err)
	}
	request, err := toolcontract.NewInputRequest(toolcontract.InputRequestConfig{
		Prompt: body, ResponseSchema: schema, ContinuationState: body,
	})
	if err != nil {
		return nil, fmt.Errorf("run input: build input request: %w", err)
	}
	return &request, nil
}

// Resolve reads the prompt the user answered from the frozen call. Asking again
// could describe something else, or need a provider that is gone.
func Resolve(continued toolcontract.Continuation) (runs.Interrupt, run.InterruptResolution, error) {
	prompt, err := DecodePrompt(continued.State())
	if err != nil {
		return nil, run.InterruptResolution{}, err
	}
	resolution, err := decodeResolution(continued.Response())
	if err != nil {
		return nil, run.InterruptResolution{}, err
	}
	if resolution.Type() != prompt.Type() {
		return nil, run.InterruptResolution{}, errors.New("run input: answer kind differs from the persisted prompt")
	}
	return prompt, resolution, nil
}

func capabilityPolicyFrom(ctx context.Context) (capabilityPolicy, bool) {
	if ctx == nil {
		return capabilityPolicy{}, false
	}
	policy, ok := ctx.Value(capabilityContextKey{}).(capabilityPolicy)
	return policy, ok
}

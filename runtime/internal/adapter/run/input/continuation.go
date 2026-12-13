package input

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"

	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

var resolutionSchema = sync.OnceValues(func() (jsonschema.Schema, error) {
	schema, err := jsonschema.For[resolutionPayload]()
	if err != nil {
		return jsonschema.Schema{}, fmt.Errorf("run input: derive resolution schema: %w", err)
	}
	return schema, nil
})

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
	body, err := admitRequirement(ctx, prompt)
	if err != nil {
		return nil, err
	}
	schema, err := resolutionSchema()
	if err != nil {
		return nil, err
	}
	// Scope returns the frozen state and answer on re-entry. The canonical
	// prompt itself carries all the information needed to resume this call.
	request, err := toolcontract.NewInputRequest(toolcontract.InputRequestConfig{
		Prompt: body, ResponseSchema: schema, ContinuationState: body,
	})
	if err != nil {
		return nil, fmt.Errorf("run input: build input request: %w", err)
	}
	return &request, nil
}

func Resolve(ctx context.Context, continued toolcontract.Continuation, prompt runs.Interrupt) (run.InterruptResolution, error) {
	body, err := admitRequirement(ctx, prompt)
	if err != nil {
		return run.InterruptResolution{}, err
	}
	if !bytes.Equal(continued.State(), body) {
		return run.InterruptResolution{}, errors.New("run input: prompt changed during continuation")
	}
	resolution, err := decodeResolution(continued.Response())
	if err != nil {
		return run.InterruptResolution{}, err
	}
	if resolution.Type() != prompt.Type() {
		return run.InterruptResolution{}, errors.New("run input: answer kind differs from the persisted prompt")
	}
	return resolution, nil
}

func Require(ctx context.Context, invocation toolcontract.Invocation, prompt runs.Interrupt) (run.InterruptResolution, *toolcontract.InputRequest, error) {
	if continued, ok := invocation.Continuation(); ok {
		resolution, err := Resolve(ctx, continued, prompt)
		return resolution, nil, err
	}
	request, err := Request(ctx, prompt)
	return run.InterruptResolution{}, request, err
}

func admitRequirement(ctx context.Context, prompt runs.Interrupt) (jsontext.Value, error) {
	promptJSON, err := encodePrompt(prompt)
	if err != nil {
		return nil, err
	}
	policy, ok := capabilityPolicyFrom(ctx)
	if !ok {
		return nil, errors.New("run input: Run capabilities are unavailable")
	}
	if !slices.Contains(policy.allowed, prompt.Type()) {
		return nil, fmt.Errorf(
			"run input: %s is outside the Run capability set",
			prompt.Type(),
		)
	}
	return promptJSON, nil
}

func capabilityPolicyFrom(ctx context.Context) (capabilityPolicy, bool) {
	if ctx == nil {
		return capabilityPolicy{}, false
	}
	policy, ok := ctx.Value(capabilityContextKey{}).(capabilityPolicy)
	return policy, ok
}

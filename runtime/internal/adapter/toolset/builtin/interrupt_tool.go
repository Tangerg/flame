package builtin

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

type interruptTool[Args any] struct {
	definition toolcontract.Definition
	signature  toolcontract.Signature[Args, string]
	interrupt  runs.InterruptFunc
	plan       func(context.Context, Args) (runs.Interrupt, error)
	resolve    func(context.Context, Args, run.InterruptResolution) (string, error)
}

func newInterruptTool[Args any](
	config toolcontract.FuncConfig,
	interrupt runs.InterruptFunc,
	plan func(context.Context, Args) (runs.Interrupt, error),
	resolve func(context.Context, Args, run.InterruptResolution) (string, error),
) (toolcontract.Tool, error) {
	signature, err := toolcontract.NewSignature[Args, string]()
	if err != nil {
		return nil, fmt.Errorf("%s: derive signature: %w", config.Name, err)
	}
	definition := toolcontract.Definition{
		Name: config.Name, Description: config.Description, Effect: config.Effect,
		InputSchema: signature.InputSchema(), OutputSchema: signature.OutputSchema(),
	}
	if err := definition.Validate(); err != nil {
		return nil, fmt.Errorf("%s: invalid definition: %w", config.Name, err)
	}
	if interrupt == nil {
		return nil, fmt.Errorf("%s: interrupt boundary is required", config.Name)
	}
	return &interruptTool[Args]{definition: definition, signature: signature, interrupt: interrupt, plan: plan, resolve: resolve}, nil
}

func (t *interruptTool[Args]) Definition() toolcontract.Definition { return t.definition }

func (t *interruptTool[Args]) InputValidator() func([]byte) error {
	return t.signature.InputValidator()
}

func (t *interruptTool[Args]) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	args, err := t.signature.Decode(invocation)
	if err != nil {
		return toolcontract.Result{}, err
	}
	prompt, err := t.plan(ctx, args)
	if err != nil {
		return toolcontract.Result{}, err
	}
	resolution, request, err := t.interrupt(ctx, invocation, prompt)
	if err != nil {
		return toolcontract.Result{}, err
	}
	if request != nil {
		return toolcontract.Result{InputRequest: request}, nil
	}
	text, err := t.resolve(ctx, args, resolution)
	if err != nil {
		return toolcontract.Result{}, err
	}
	output, err := t.signature.Encode(text)
	if err != nil {
		return toolcontract.Result{}, err
	}
	return toolcontract.Result{Output: output}, nil
}

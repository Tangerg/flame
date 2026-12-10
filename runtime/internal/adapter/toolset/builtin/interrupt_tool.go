package builtin

import (
	"context"
	jsonv2 "encoding/json/v2"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

type interruptTool[Args any] struct {
	definition toolcontract.Definition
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
	raw, err := framevalue.SchemaFor[Args]()
	if err != nil {
		return nil, fmt.Errorf("%s: derive input schema: %w", config.Name, err)
	}
	schema, err := jsonschema.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: compile input schema: %w", config.Name, err)
	}
	definition := toolcontract.Definition{Name: config.Name, Description: config.Description, InputSchema: schema}
	if err := definition.Validate(); err != nil {
		return nil, fmt.Errorf("%s: invalid definition: %w", config.Name, err)
	}
	if interrupt == nil {
		return nil, fmt.Errorf("%s: interrupt boundary is required", config.Name)
	}
	return &interruptTool[Args]{definition: definition, interrupt: interrupt, plan: plan, resolve: resolve}, nil
}

func (t *interruptTool[Args]) Definition() toolcontract.Definition { return t.definition }

func (t *interruptTool[Args]) InputValidator() func([]byte) error {
	return func(arguments []byte) error {
		var args Args
		return jsonv2.Unmarshal(arguments, &args, jsonv2.RejectUnknownMembers(true))
	}
}

func (t *interruptTool[Args]) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	var args Args
	if err := jsonv2.Unmarshal(invocation.Arguments(), &args, jsonv2.RejectUnknownMembers(true)); err != nil {
		return toolcontract.Result{}, fmt.Errorf("%s: decode arguments: %w", t.definition.Name, err)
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
	output := toolcontract.NewTextOutput(text)
	if err := output.Validate(); err != nil {
		return toolcontract.Result{}, err
	}
	return toolcontract.Result{Output: output}, nil
}

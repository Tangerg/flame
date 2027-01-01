package plugin

import (
	"context"
	"fmt"
	"strings"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

// ToolConfig is what a Tool is called. The model chooses it by Name and
// Description, and people see its Title.
type ToolConfig struct {
	Name        string
	Title       string
	Description string
}

// NewQueryTool builds a model Tool that changes nothing over wire types.
// Published Flame JSON is camelCase while every Tool the model reads is
// snake_case, so the wire types stay the single owner of each field and only
// their names are projected. The projection follows the wire schema: map keys
// and opaque values keep their spelling.
func NewQueryTool[P, R any](config ToolConfig, query func(context.Context, P) (R, error)) (Tool, error) {
	if query == nil {
		return Tool{}, fmt.Errorf("plugin: tool %q requires a query", config.Name)
	}
	model, err := newModelTool[P, R](config, toolcontract.EffectSafe)
	if err != nil {
		return Tool{}, err
	}
	binding, err := toolcontract.Bind(queryTool[P, R]{model, query})
	return Tool{binding: binding}, err
}

// ToolCommand shares Frame's typed invocation handler with the model Tool.
// The invocation retains the exact model arguments for receipt identity. P is
// their decoded value with wire field names.
type ToolCommand[P, R any] struct {
	Method  string
	Execute func(context.Context, frame.Invocation, P) (R, error)
	// Failure states a result that the model has to read as a failed call.
	Failure func(R) error
}

// NewCommandTool builds a model Tool over the wire types of NewQueryTool whose
// command leaves a receipt. After an error that is not a refusal, that receipt
// decides whether the command took effect.
func NewCommandTool[P, R any](config ToolConfig, command ToolCommand[P, R]) (Tool, error) {
	if !frame.ValidName(command.Method) || command.Execute == nil {
		return Tool{}, fmt.Errorf("plugin: tool %q requires a command method and handler", config.Name)
	}
	model, err := newModelTool[P, R](config, toolcontract.EffectUnsafe)
	if err != nil {
		return Tool{}, err
	}
	served := commandTool[P, R]{model, command}
	binding, err := toolcontract.Bind(served)
	return Tool{binding: binding, receipt: commandReceipt{method: command.Method, decode: func(reply []byte) (toolcontract.Result, error) {
		return served.outcome(DecodeReply[R](reply))
	}}}, err
}

func newModelTool[P, R any](config ToolConfig, effect toolcontract.Effect) (*modelTool[P, R], error) {
	if strings.TrimSpace(config.Title) == "" || strings.TrimSpace(config.Description) == "" {
		return nil, fmt.Errorf("plugin: tool %q requires a title and description", config.Name)
	}
	signature, err := toolcontract.NewSignature[P, R]()
	if err != nil {
		return nil, fmt.Errorf("plugin: tool %q signature: %w", config.Name, err)
	}
	definition := toolcontract.Definition{
		Name: config.Name, Title: config.Title, Description: config.Description, Effect: effect,
		InputSchema: signature.InputSchema(), OutputSchema: signature.OutputSchema(),
	}
	var input, output *projection
	if definition.InputSchema, input, err = modelSchema(definition.InputSchema, toWire); err != nil {
		return nil, fmt.Errorf("plugin: tool %q input: %w", config.Name, err)
	}
	if definition.OutputSchema, output, err = modelSchema(definition.OutputSchema, toModel); err != nil {
		return nil, fmt.Errorf("plugin: tool %q output: %w", config.Name, err)
	}
	if err := definition.Validate(); err != nil {
		return nil, fmt.Errorf("plugin: tool %q: %w", config.Name, err)
	}
	return &modelTool[P, R]{
		definition: definition,
		input:      input,
		output:     output,
		signature:  signature,
	}, nil
}

// WireInput projects a retained model document back to its wire field names.
// Live Tool handlers receive the typed projection directly.
func WireInput[P any](admitted framevalue.JSON) (framevalue.JSON, error) {
	schema, err := jsonschema.For[P]()
	if err != nil {
		return framevalue.JSON{}, err
	}
	_, input, err := modelSchema(schema, toWire)
	if err != nil {
		return framevalue.JSON{}, err
	}
	if input == nil {
		return admitted, admitted.Validate()
	}
	wire, err := input.translate(admitted.Bytes())
	if err != nil {
		return framevalue.JSON{}, err
	}
	return framevalue.ParseJSON(wire)
}

type modelTool[P, R any] struct {
	definition toolcontract.Definition
	input      *projection
	output     *projection
	signature  toolcontract.Signature[P, R]
}

type queryTool[P, R any] struct {
	*modelTool[P, R]
	query func(context.Context, P) (R, error)
}

type commandTool[P, R any] struct {
	*modelTool[P, R]
	command ToolCommand[P, R]
}

func (t modelTool[P, R]) Definition() toolcontract.Definition { return t.definition }

func (t modelTool[P, R]) decode(invocation toolcontract.Invocation) (P, error) {
	arguments := []byte(invocation.Arguments())
	if t.input != nil {
		wire, err := t.input.translate(arguments)
		if err != nil {
			var zero P
			return zero, err
		}
		arguments = wire
	}
	return t.signature.Decode(arguments)
}

func (t queryTool[P, R]) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	input, err := t.decode(invocation)
	if err != nil {
		return toolcontract.Result{}, inputFailure(err)
	}
	result, err := t.result(t.query(ctx, input))
	return result, ToolFailure(toolcontract.EffectSafe, err)
}

func (t commandTool[P, R]) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	input, err := t.decode(invocation)
	if err != nil {
		return toolcontract.Result{}, inputFailure(err)
	}
	command, err := commandInvocation(invocation, t.command.Method)
	if err != nil {
		return toolcontract.Result{}, endedFailure(err)
	}
	return t.outcome(t.command.Execute(ctx, command, input))
}

func (t commandTool[P, R]) outcome(value R, err error) (toolcontract.Result, error) {
	if err == nil && t.command.Failure != nil {
		err = t.command.Failure(value)
	}
	return t.result(value, err)
}

func (t modelTool[P, R]) result(value R, err error) (toolcontract.Result, error) {
	if err != nil {
		return toolcontract.Result{}, err
	}
	output, err := t.signature.Encode(value)
	if err != nil {
		return toolcontract.Result{}, fmt.Errorf("plugin: encode tool result: %w", err)
	}
	if t.output != nil {
		output.Details, err = t.output.translate(output.Details)
		if err != nil {
			return toolcontract.Result{}, err
		}
	}
	return toolcontract.Result{Output: output}, nil
}

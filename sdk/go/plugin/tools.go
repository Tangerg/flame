// Package plugin defines what Runtime and the backend of a plugin say to each
// other beyond the plugin's own contracts: the roles of models, the Tools, the
// methods of the host and the receipts of commands.
package plugin

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

const ToolsReference = "io.github.tangerg.flame/tools"

// ToolCommandPrefix keeps a Tool call's command identity apart from the
// backend's business commands that share its receipt store.
const ToolCommandPrefix = "tool:"

const unknownToolCode = "unknown_tool"

type ToolCall struct {
	Name      string         `json:"name"`
	Arguments jsontext.Value `json:"arguments"`
	Execution Execution      `json:"execution"`
}

// ToolCatalog is a backend's model Tools. Summary tells a model what the group
// is for before it loads any of them.
type ToolCatalog struct {
	Summary string                    `json:"summary,omitzero"`
	Tools   []toolcontract.Definition `json:"tools"`
}

type ToolMethods struct {
	List       frame.TypedMethod[struct{}, ToolCatalog]
	Call       frame.TypedMethod[ToolCall, ToolResult]
	Receipt    frame.TypedMethod[ReceiptRequest, ToolReceipt]
	capability frame.Capability
}

func NewToolMethods() (ToolMethods, error) { return toolMethods() }

var toolMethods = sync.OnceValues(func() (ToolMethods, error) {
	list, listErr := frame.NewTypedMethod[struct{}, ToolCatalog](frame.MethodConfig{Name: "list", Kind: frame.Query, Description: "List the backend's model Tools."})
	call, callErr := frame.NewTypedMethod[ToolCall, ToolResult](frame.MethodConfig{Name: "call", Kind: frame.Command, Description: "Call one model Tool in its captured Run context."})
	receipt, receiptErr := frame.NewTypedMethod[ReceiptRequest, ToolReceipt](frame.MethodConfig{Name: "receipt", Kind: frame.Query, Description: "Read the retained result of a Tool call whose answer was lost."})
	if err := errors.Join(listErr, callErr, receiptErr); err != nil {
		return ToolMethods{}, err
	}
	capability, err := frame.NewCapability(ToolsReference, list.Method(), call.Method(), receipt.Method())
	if err != nil {
		return ToolMethods{}, err
	}
	return ToolMethods{List: list, Call: call, Receipt: receipt, capability: capability}, nil
})

func ToolsCapability() (frame.Capability, error) {
	methods, err := NewToolMethods()
	return methods.capability, err
}

// Tool is one model Tool a backend serves. A query changes nothing. A command
// leaves a receipt, the only evidence of what an interrupted call did.
type Tool struct {
	binding toolcontract.Binding
	receipt commandReceipt
}

type commandReceipt struct {
	method string
	decode func([]byte) (toolcontract.Result, error)
}

func (t Tool) Definition() toolcontract.Definition { return t.binding.Contract().Definition() }

func (t Tool) command() bool { return t.receipt.decode != nil }

// Tools answers a call with the result or failure the model reads. The outcome
// stays unknown only for a command that was admitted and never ended. Without
// receipts the backend cannot serve a command.
func (c *Commands) Tools(summary string, tools []Tool) (frame.Service, error) {
	methods, err := NewToolMethods()
	if err != nil {
		return frame.Service{}, err
	}
	server := toolServer{tools: make(map[string]Tool, len(tools)), commands: c}
	catalog := ToolCatalog{Summary: summary, Tools: make([]toolcontract.Definition, 0, len(tools))}
	for _, served := range tools {
		definition := served.Definition()
		if err := definition.Validate(); err != nil {
			return frame.Service{}, err
		}
		if _, exists := server.tools[definition.Name]; exists {
			return frame.Service{}, fmt.Errorf("plugin: duplicate tool %q", definition.Name)
		}
		if served.command() && c.store == nil {
			return frame.Service{}, fmt.Errorf("plugin: command tool %q requires a receipt store", definition.Name)
		}
		server.tools[definition.Name] = served
		catalog.Tools = append(catalog.Tools, definition)
	}
	list, listErr := methods.List.ImplementQuery(func(context.Context, struct{}) (ToolCatalog, error) {
		return catalog, nil
	})
	call, callErr := methods.Call.ImplementCommand(server.call)
	receipt, receiptErr := methods.Receipt.ImplementQuery(server.receipt)
	if err := errors.Join(listErr, callErr, receiptErr); err != nil {
		return frame.Service{}, err
	}
	service, err := frame.Implement(methods.capability, list, call, receipt)
	if err != nil {
		return frame.Service{}, err
	}
	return decorate(service, c.inTurn)
}

type toolServer struct {
	tools    map[string]Tool
	commands *Commands
}

func (s toolServer) call(ctx context.Context, id string, call ToolCall) (ToolResult, error) {
	served, found := s.tools[call.Name]
	if !found {
		return ToolResult{}, &frame.Refusal{Code: unknownToolCode, Message: "plugin: unknown tool"}
	}
	ctx, invocation, err := served.prepare(ctx, id, call)
	if err != nil {
		return servedResult(toolcontract.Result{}, endedFailure(err))
	}
	if served.command() {
		return s.callCommand(ctx, served, invocation)
	}
	result, err := served.binding.Call(ctx, invocation)
	return servedResult(result, ToolFailure(toolcontract.EffectSafe, err))
}

func (s toolServer) callCommand(ctx context.Context, served Tool, invocation toolcontract.Invocation) (ToolResult, error) {
	input, err := framevalue.ParseJSON([]byte(invocation.Arguments()))
	if err != nil {
		return servedResult(toolcontract.Result{}, endedFailure(err))
	}
	command, err := frame.NewCommandInvocation(string(invocation.IdempotencyKey()), served.receipt.method, input)
	if err != nil {
		return servedResult(toolcontract.Result{}, endedFailure(err))
	}
	result, err := served.binding.Call(ctx, invocation)
	if _, failed := toolcontract.ClassifyFailure(err); err == nil || failed {
		return servedResult(result, err)
	}
	reply, admitted, readErr := s.commands.end(ctx, command, err)
	if readErr != nil {
		return ToolResult{}, errors.Join(frame.ErrOutcomeUnknown, err, readErr)
	}
	ended, readErr := served.ended(reply, admitted, err)
	if readErr != nil || ended == nil {
		return ToolResult{}, errors.Join(frame.ErrOutcomeUnknown, err, readErr)
	}
	return *ended, nil
}

func (s toolServer) receipt(ctx context.Context, request ReceiptRequest) (ToolReceipt, error) {
	served, found := s.tools[request.Method]
	if !found || !served.command() {
		return ToolReceipt{}, nil
	}
	// The store knows the business command that the call admits, not the Tool.
	request.Method = served.receipt.method
	reply, admitted, err := s.commands.retained(ctx, request)
	if err != nil {
		return ToolReceipt{}, err
	}
	result, err := served.ended(reply, admitted, errNeverAdmitted)
	return ToolReceipt{Result: result}, err
}

// ended is how a command Tool ended, or nil for one that was interrupted.
// cause explains a command that never took effect.
func (t Tool) ended(reply jsontext.Value, admitted bool, cause error) (*ToolResult, error) {
	if admitted && len(reply) == 0 {
		return nil, nil
	}
	var result toolcontract.Result
	err := endedFailure(cause)
	if admitted {
		result, err = t.receipt.decode(reply)
		if err == nil {
			err = t.binding.Contract().ValidateResult(result)
		}
	}
	outcome, err := servedResult(result, ToolFailure(toolcontract.EffectUnsafe, err))
	if err != nil {
		return nil, err
	}
	return &outcome, nil
}

func (t Tool) prepare(ctx context.Context, id string, call ToolCall) (context.Context, toolcontract.Invocation, error) {
	ctx, err := WithExecution(ctx, call.Execution)
	if err != nil {
		return ctx, toolcontract.Invocation{}, err
	}
	invocation, err := t.binding.Contract().Prepare(toolcontract.Request{Name: call.Name, Arguments: string(call.Arguments)}, toolcontract.Admission{IdempotencyKey: toolcontract.IdempotencyKey(id)})
	if rejection, public := toolcontract.ClassifyInputRejection(err); public {
		err = toolFailure(toolcontract.FailureKindRejected, rejection.Message(), err)
	}
	return ctx, invocation, err
}

func servedResult(result toolcontract.Result, err error) (ToolResult, error) {
	if failure, definite := toolcontract.ClassifyFailure(err); definite {
		return ToolResult{Output: failure.Output(), FailureKind: failure.Kind()}, nil
	}
	return ToolResult{Output: result.Output}, err
}

// ToolCallCommandID derives the command identity Runtime gives a model Tool call.
func ToolCallCommandID(callID string) (string, error) {
	id := ToolCommandPrefix + callID
	return id, CommandID(id).Validate()
}

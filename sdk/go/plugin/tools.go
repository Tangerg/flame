package plugin

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/tool"
)

const ToolsReference = "io.github.tangerg.flame/tools"

// ToolCommandPrefix keeps a Tool call's command identity apart from the
// backend's business commands that share its receipt store.
const ToolCommandPrefix = "tool:"

const unknownToolCode = "unknown_tool"

type ToolCall struct {
	Name      string         `json:"name"`
	Arguments jsontext.Value `json:"arguments"`
	Context   ToolContext    `json:"context"`
}

// ToolCatalog is a backend's model Tools. Summary tells a model what the group
// is for before it loads any of them.
type ToolCatalog struct {
	Summary string            `json:"summary,omitzero"`
	Tools   []tool.Definition `json:"tools"`
}

type ToolMethods struct {
	List    frame.TypedMethod[struct{}, ToolCatalog]
	Call    frame.TypedMethod[ToolCall, ToolResult]
	Receipt frame.TypedMethod[ReceiptRequest, ToolReceipt]
}

func NewToolMethods() (ToolMethods, error) {
	list, listErr := frame.NewTypedMethod[struct{}, ToolCatalog](frame.MethodConfig{Name: "list", Kind: frame.Query, Description: "List the backend's model Tools."})
	call, callErr := frame.NewTypedMethod[ToolCall, ToolResult](frame.MethodConfig{Name: "call", Kind: frame.Command, Description: "Call one model Tool in its captured Run context."})
	receipt, receiptErr := frame.NewTypedMethod[ReceiptRequest, ToolReceipt](frame.MethodConfig{Name: "receipt", Kind: frame.Query, Description: "Read the retained result of a Tool call whose answer was lost."})
	return ToolMethods{List: list, Call: call, Receipt: receipt}, errors.Join(listErr, callErr, receiptErr)
}

func ToolsCapability() (frame.Capability, error) {
	methods, err := NewToolMethods()
	if err != nil {
		return frame.Capability{}, err
	}
	return frame.NewCapability(ToolsReference, methods.List.Method(), methods.Call.Method(), methods.Receipt.Method())
}

type ToolReceipts func(context.Context, ReceiptRequest) (ToolReceipt, error)

// ServeTools answers a Tool call with Scope's result or classified failure.
// Any other failure leaves the call's outcome unknown. Without receipts the
// backend retains no Tool outcome, so a lost reply stays unknown.
func ServeTools(summary string, tools []tool.Tool, receipts ToolReceipts) (frame.Service, error) {
	methods, err := NewToolMethods()
	if err != nil {
		return nil, err
	}
	bindings := make(map[string]tool.Binding, len(tools))
	definitions := make([]tool.Definition, 0, len(tools))
	for _, executable := range tools {
		binding, err := tool.Bind(executable)
		if err != nil {
			return nil, err
		}
		name := binding.Contract().Name()
		if _, exists := bindings[name]; exists {
			return nil, fmt.Errorf("plugin: duplicate Tool %q", name)
		}
		bindings[name] = binding
		definitions = append(definitions, binding.Contract().Definition())
	}
	if receipts == nil {
		receipts = func(context.Context, ReceiptRequest) (ToolReceipt, error) {
			return ToolReceipt{}, errors.New("plugin: backend retains no Tool outcomes")
		}
	}
	capability, err := ToolsCapability()
	if err != nil {
		return nil, err
	}
	catalog := ToolCatalog{Summary: summary, Tools: definitions}
	list, listErr := methods.List.ImplementQuery(func(context.Context, struct{}) (ToolCatalog, error) {
		return catalog, nil
	})
	call, callErr := methods.Call.ImplementCommand(func(ctx context.Context, id string, call ToolCall) (ToolResult, error) {
		binding, found := bindings[call.Name]
		if !found {
			return ToolResult{}, &frame.Refusal{Code: unknownToolCode, Message: "plugin: unknown Tool"}
		}
		return callTool(ctx, binding, id, call)
	})
	receipt, receiptErr := methods.Receipt.ImplementQuery(receipts)
	if err := errors.Join(listErr, callErr, receiptErr); err != nil {
		return nil, err
	}
	return frame.Implement(capability, list, call, receipt)
}

func callTool(ctx context.Context, binding tool.Binding, id string, call ToolCall) (ToolResult, error) {
	arguments := call.Arguments
	if len(arguments) == 0 {
		arguments = jsontext.Value("{}")
	}
	input, err := framevalue.ParseJSON(arguments)
	if err != nil {
		return ToolResult{}, err
	}
	ctx, err = WithToolContext(ctx, call.Context)
	if err != nil {
		return ToolResult{}, err
	}
	ctx = context.WithValue(ctx, toolCallKey{}, admittedToolCall{id: id, input: input})
	invocation, err := binding.Contract().Prepare(tool.Request{Name: call.Name, Arguments: string(arguments)}, tool.Admission{})
	if err != nil {
		rejection, public := tool.ClassifyInputRejection(err)
		if !public {
			return ToolResult{}, err
		}
		return ToolResult{Output: tool.NewTextOutput(rejection.Message()), IsError: true}, nil
	}
	result, err := binding.Call(ctx, invocation)
	if err != nil {
		failure, known := tool.ClassifyFailure(err)
		if !known {
			return ToolResult{}, err
		}
		return ToolResult{Output: failure.Output(), IsError: true}, nil
	}
	if result.InputRequest != nil {
		return ToolResult{}, errors.New("plugin: Tool requested input the call cannot continue")
	}
	if err := result.Output.Validate(); err != nil {
		return ToolResult{}, err
	}
	return ToolResult{Output: result.Output}, nil
}

type toolCallKey struct{}

type admittedToolCall struct {
	id    string
	input framevalue.JSON
}

// ToolCommandID is the Frame command identity of the Tool call being served.
func ToolCommandID(ctx context.Context) (string, error) {
	call, found := ctx.Value(toolCallKey{}).(admittedToolCall)
	if !found {
		return "", errors.New("plugin: Tool call identity is required")
	}
	return call.id, nil
}

// ToolInput is the call's original arguments, the authority its receipt compares.
func ToolInput(ctx context.Context) (framevalue.JSON, error) {
	call, found := ctx.Value(toolCallKey{}).(admittedToolCall)
	if !found {
		return framevalue.JSON{}, errors.New("plugin: Tool call input is required")
	}
	return call.input, nil
}

// ToolCallCommandID derives the command identity Runtime gives a model Tool call.
func ToolCallCommandID(callID string) (string, error) {
	id := ToolCommandPrefix + callID
	return id, CommandID(id).Validate()
}

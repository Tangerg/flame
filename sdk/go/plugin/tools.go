package plugin

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"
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

type commandReceipt struct {
	method string
	decode func([]byte) (tool.Result, error)
}

type servedTool struct {
	binding tool.Binding
	receipt commandReceipt
}

// ServeTools answers a Tool call with Scope's result or classified failure.
// Any other failure leaves the call's outcome unknown. Without receipts the
// backend cannot serve a command Tool.
func ServeTools(summary string, tools []tool.Tool, read ReceiptReader) (frame.Service, error) {
	methods, err := NewToolMethods()
	if err != nil {
		return frame.Service{}, err
	}
	bindings := make(map[string]servedTool, len(tools))
	definitions := make([]tool.Definition, 0, len(tools))
	for _, executable := range tools {
		binding, err := tool.Bind(executable)
		if err != nil {
			return frame.Service{}, err
		}
		name := binding.Contract().Name()
		if _, exists := bindings[name]; exists {
			return frame.Service{}, fmt.Errorf("plugin: duplicate Tool %q", name)
		}
		entry := servedTool{binding: binding}
		if command, ok := executable.(interface{ receipt() commandReceipt }); ok {
			if read == nil {
				return frame.Service{}, fmt.Errorf("plugin: command Tool %q requires a receipt reader", name)
			}
			entry.receipt = command.receipt()
		}
		bindings[name] = entry
		definitions = append(definitions, binding.Contract().Definition())
	}
	catalog := ToolCatalog{Summary: summary, Tools: definitions}
	list, listErr := methods.List.ImplementQuery(func(context.Context, struct{}) (ToolCatalog, error) {
		return catalog, nil
	})
	call, callErr := methods.Call.ImplementCommand(func(ctx context.Context, id string, call ToolCall) (ToolResult, error) {
		entry, found := bindings[call.Name]
		if !found {
			return ToolResult{}, &frame.Refusal{Code: unknownToolCode, Message: "plugin: unknown Tool"}
		}
		return callTool(ctx, entry.binding, id, call)
	})
	receipt, receiptErr := methods.Receipt.ImplementQuery(func(ctx context.Context, request ReceiptRequest) (ToolReceipt, error) {
		entry := bindings[request.Method]
		if entry.receipt.decode == nil {
			return ToolReceipt{}, nil
		}
		request.Method = entry.receipt.method
		stored, err := read(ctx, request)
		if err != nil || !stored.HasReply() {
			return ToolReceipt{}, err
		}
		result, err := entry.receipt.decode(stored.Reply)
		if err == nil {
			err = entry.binding.Contract().ValidateResult(result)
		}
		outcome, err := servedResult(result, err)
		if err != nil {
			return ToolReceipt{}, err
		}
		return ToolReceipt{Result: &outcome}, nil
	})
	if err := errors.Join(listErr, callErr, receiptErr); err != nil {
		return frame.Service{}, err
	}
	return frame.Implement(methods.capability, list, call, receipt)
}

func callTool(ctx context.Context, binding tool.Binding, id string, call ToolCall) (ToolResult, error) {
	ctx, err := WithToolContext(ctx, call.Context)
	if err != nil {
		return ToolResult{}, err
	}
	invocation, err := binding.Contract().Prepare(tool.Request{Name: call.Name, Arguments: string(call.Arguments)}, tool.Admission{IdempotencyKey: tool.IdempotencyKey(id)})
	if err != nil {
		rejection, public := tool.ClassifyInputRejection(err)
		if !public {
			return ToolResult{}, err
		}
		return ToolResult{Output: tool.NewTextOutput(rejection.Message()), FailureKind: tool.FailureKindRejected}, nil
	}
	return servedResult(binding.Call(ctx, invocation))
}

func servedResult(result tool.Result, err error) (ToolResult, error) {
	if err != nil {
		failure, known := tool.ClassifyFailure(err)
		if !known {
			return ToolResult{}, err
		}
		return ToolResult{Output: failure.Output(), FailureKind: failure.Kind()}, nil
	}
	if result.InputRequest != nil {
		return ToolResult{}, errors.New("plugin: Tool requested input the call cannot continue")
	}
	if err := result.Output.Validate(); err != nil {
		return ToolResult{}, err
	}
	return ToolResult{Output: result.Output}, nil
}

// ToolCallCommandID derives the command identity Runtime gives a model Tool call.
func ToolCallCommandID(callID string) (string, error) {
	id := ToolCommandPrefix + callID
	return id, CommandID(id).Validate()
}

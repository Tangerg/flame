package plugin

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"sync"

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
	binding tool.Binding
	receipt commandReceipt
}

type commandReceipt struct {
	method string
	decode func([]byte) (tool.Result, error)
}

func (t Tool) Definition() tool.Definition { return t.binding.Contract().Definition() }

func (t Tool) command() bool { return t.receipt.decode != nil }

// ServeTools answers a call with the result or failure the model reads. The
// outcome stays unknown only for a command whose receipt shows that it was
// admitted and holds no reply. Without receipts the backend cannot serve a
// command.
func ServeTools(summary string, tools []Tool, read ReceiptReader) (frame.Service, error) {
	methods, err := NewToolMethods()
	if err != nil {
		return frame.Service{}, err
	}
	server := &toolServer{tools: make(map[string]Tool, len(tools)), read: read, commands: attempts{running: make(map[string]chan struct{})}}
	catalog := ToolCatalog{Summary: summary, Tools: make([]tool.Definition, 0, len(tools))}
	for _, served := range tools {
		definition := served.Definition()
		if err := definition.Validate(); err != nil {
			return frame.Service{}, err
		}
		if _, exists := server.tools[definition.Name]; exists {
			return frame.Service{}, fmt.Errorf("plugin: duplicate Tool %q", definition.Name)
		}
		if served.command() && read == nil {
			return frame.Service{}, fmt.Errorf("plugin: command Tool %q requires a receipt reader", definition.Name)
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
	return frame.Implement(methods.capability, list, call, receipt)
}

type toolServer struct {
	tools    map[string]Tool
	read     ReceiptReader
	commands attempts
}

func (s *toolServer) call(ctx context.Context, id string, call ToolCall) (ToolResult, error) {
	served, found := s.tools[call.Name]
	if !found {
		return ToolResult{}, &frame.Refusal{Code: unknownToolCode, Message: "plugin: unknown Tool"}
	}
	ctx, invocation, err := served.prepare(ctx, id, call)
	if err != nil {
		return servedResult(tool.Result{}, endedFailure(err))
	}
	if served.command() {
		return s.callCommand(ctx, served, invocation)
	}
	result, err := served.binding.Call(ctx, invocation)
	return servedResult(result, ToolFailure(tool.EffectSafe, err))
}

func (s *toolServer) callCommand(ctx context.Context, served Tool, invocation tool.Invocation) (ToolResult, error) {
	id := string(invocation.IdempotencyKey())
	input, err := framevalue.ParseJSON([]byte(invocation.Arguments()))
	if err != nil {
		return servedResult(tool.Result{}, endedFailure(err))
	}
	ended, err := s.commands.begin(id)
	if err != nil {
		return ToolResult{}, err
	}
	defer ended()
	// A receipt read before the command began has already answered that it never
	// took effect.
	if err := frame.ContextError(ctx); err != nil {
		return servedResult(tool.Result{}, endedFailure(err))
	}
	result, err := served.binding.Call(ctx, invocation)
	if _, refused := frame.RefusalOf(err); err == nil || refused {
		return servedResult(result, ToolFailure(tool.EffectUnsafe, err))
	}
	retained, readErr := s.retained(context.WithoutCancel(ctx), served, ReceiptRequest{ID: CommandID(id), InputDigest: input.Digest()}, err)
	if readErr != nil || retained == nil {
		return ToolResult{}, errors.Join(frame.ErrOutcomeUnknown, err, readErr)
	}
	return *retained, nil
}

var errNeverAdmitted = errors.New("the call ended before it took effect")

// A caller asks for a receipt after its call returned. Frame has then canceled
// a call that is still running, so one that has not begun cannot take effect.
func (s *toolServer) receipt(ctx context.Context, request ReceiptRequest) (ToolReceipt, error) {
	served, found := s.tools[request.Method]
	if !found || !served.command() {
		return ToolReceipt{}, nil
	}
	if err := s.commands.wait(ctx, string(request.ID)); err != nil {
		return ToolReceipt{}, err
	}
	result, err := s.retained(ctx, served, request, errNeverAdmitted)
	return ToolReceipt{Result: result}, err
}

// retained reads how a command Tool ended from its receipt, or nil while that
// is unknown. cause explains a command that never took effect.
func (s *toolServer) retained(ctx context.Context, served Tool, request ReceiptRequest, cause error) (*ToolResult, error) {
	request.Method = served.receipt.method
	receipt, admitted, err := s.read(ctx, request)
	if errors.Is(err, frame.ErrConflict) {
		// The identity belongs to another command, so this one was never admitted.
		admitted, err = false, nil
	}
	if err != nil || admitted && !receipt.HasReply() {
		return nil, err
	}
	var result tool.Result
	err = endedFailure(cause)
	if admitted {
		result, err = served.receipt.decode(receipt.Reply)
		if err == nil {
			err = served.binding.Contract().ValidateResult(result)
		}
	}
	outcome, err := servedResult(result, ToolFailure(tool.EffectUnsafe, err))
	if err != nil {
		return nil, err
	}
	return &outcome, nil
}

func (t Tool) prepare(ctx context.Context, id string, call ToolCall) (context.Context, tool.Invocation, error) {
	ctx, err := WithToolContext(ctx, call.Context)
	if err != nil {
		return ctx, tool.Invocation{}, err
	}
	invocation, err := t.binding.Contract().Prepare(tool.Request{Name: call.Name, Arguments: string(call.Arguments)}, tool.Admission{IdempotencyKey: tool.IdempotencyKey(id)})
	if rejection, public := tool.ClassifyInputRejection(err); public {
		err = toolFailure(tool.FailureKindRejected, rejection.Message(), err)
	}
	return ctx, invocation, err
}

func servedResult(result tool.Result, err error) (ToolResult, error) {
	if failure, definite := tool.ClassifyFailure(err); definite {
		return ToolResult{Output: failure.Output(), FailureKind: failure.Kind()}, nil
	}
	return ToolResult{Output: result.Output}, err
}

// attempts are the commands still running in this process. Frame answers a
// canceled caller before the command has ended.
type attempts struct {
	mu      sync.Mutex
	running map[string]chan struct{}
}

func (a *attempts) begin(id string) (end func(), err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, active := a.running[id]; active {
		return nil, fmt.Errorf("%w: plugin: command %s is still running", frame.ErrOutcomeUnknown, id)
	}
	ended := make(chan struct{})
	a.running[id] = ended
	return func() {
		a.mu.Lock()
		delete(a.running, id)
		a.mu.Unlock()
		close(ended)
	}, nil
}

func (a *attempts) wait(ctx context.Context, id string) error {
	a.mu.Lock()
	ended, active := a.running[id]
	a.mu.Unlock()
	if !active {
		return nil
	}
	select {
	case <-ended:
		return nil
	case <-ctx.Done():
		return frame.ContextError(ctx)
	}
}

// ToolCallCommandID derives the command identity Runtime gives a model Tool call.
func ToolCallCommandID(callID string) (string, error) {
	id := ToolCommandPrefix + callID
	return id, CommandID(id).Validate()
}

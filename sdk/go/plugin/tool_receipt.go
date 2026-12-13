package plugin

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/tool"
)

type ToolReceipt struct {
	Result *ToolResult `json:"result,omitzero"`
}

// ToolFailureKind projects Scope's definite failures into the portable schema.
// An unknown outcome cannot cross the wire as a ToolResult.
type ToolFailureKind tool.FailureKind

func (ToolFailureKind) JSONSchemaEnum() []string {
	return []string{string(tool.FailureKindRejected), string(tool.FailureKindFailed)}
}

type ToolResult struct {
	Output      tool.Output     `json:"output"`
	FailureKind ToolFailureKind `json:"failureKind,omitzero"`
}

// ToolOutcome is the Scope result of a served Tool call.
func (r ToolResult) ToolOutcome() (tool.Result, error) {
	if r.FailureKind == "" {
		return tool.Result{Output: r.Output}, nil
	}
	config := tool.FailureConfig{Kind: tool.FailureKind(r.FailureKind), Output: r.Output}
	if config.Kind == tool.FailureKindFailed {
		config.Cause = errors.New("plugin: Tool failed")
	}
	failure, err := tool.NewFailure(config)
	if err != nil {
		return tool.Result{}, err
	}
	return tool.Result{}, failure
}

func ReadToolReceipt(ctx context.Context, tools frame.Service, callID, remote string, admitted framevalue.JSON) (*ToolResult, error) {
	if err := admitted.Validate(); err != nil {
		return nil, err
	}
	id, err := ToolCallCommandID(callID)
	if err != nil {
		return nil, err
	}
	request := ReceiptRequest{ID: CommandID(id), Method: remote, InputDigest: admitted.Digest()}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	methods, err := NewToolMethods()
	if err != nil {
		return nil, err
	}
	receipt, err := methods.Receipt.Query(ctx, tools, request)
	if err != nil {
		return nil, err
	}
	return receipt.Result, nil
}

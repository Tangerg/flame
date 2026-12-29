package plugin

import (
	"context"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type ToolReceipt struct {
	Result *ToolResult `json:"result,omitzero"`
}

type ToolResult struct {
	Output      toolcontract.Output      `json:"output"`
	FailureKind toolcontract.FailureKind `json:"failureKind,omitzero"`
}

// ToolOutcome is the Scope result of a served Tool call.
func (r ToolResult) ToolOutcome() (toolcontract.Result, error) {
	if r.FailureKind == "" {
		return toolcontract.Result{Output: r.Output}, nil
	}
	failure, err := toolcontract.NewFailure(toolcontract.FailureConfig{Kind: r.FailureKind, Output: r.Output})
	if err != nil {
		return toolcontract.Result{}, err
	}
	return toolcontract.Result{}, failure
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

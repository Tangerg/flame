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

type ToolResult struct {
	Output  tool.Output `json:"output"`
	IsError bool        `json:"isError,omitzero"`
}

// ToolOutcome is the Scope result of a served Tool call.
func (r ToolResult) ToolOutcome() (tool.Result, error) {
	if !r.IsError {
		return tool.Result{Output: r.Output}, nil
	}
	failure, err := tool.NewFailure(tool.FailureConfig{Kind: tool.FailureKindFailed, Cause: errors.New("plugin: Tool failed"), Output: r.Output})
	if err != nil {
		return tool.Result{}, err
	}
	return tool.Result{}, failure
}

func ReadToolReceipt(ctx context.Context, tools frame.Service, callID, remote string, admitted framevalue.JSON) (*tool.Output, error) {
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
	if receipt.Result == nil {
		return nil, nil
	}
	output := receipt.Result.Output
	_, err = receipt.Result.ToolOutcome()
	return &output, err
}

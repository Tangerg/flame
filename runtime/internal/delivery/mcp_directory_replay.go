package delivery

import (
	"context"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func directoryReplay[Params any](invoke func(*Handler, context.Context, Params, operation.ReplayClaim) error) func(*Handler, context.Context, Params, keyedCall) protocol.OperationResult {
	return func(s *Handler, ctx context.Context, in Params, call keyedCall) protocol.OperationResult {
		receipt := operation.ReplayClaim{Key: call.key, Fingerprint: call.fingerprint}
		payload, err := call.replay.InvokeRecoverable(ctx, call.key, call.fingerprint, call.admit, func(retained bool) error {
			if retained {
				return s.mcp.RecoverDirectoryChange(ctx, receipt)
			}
			return invoke(s, ctx, in, receipt)
		}, func(cause error) ([]byte, error) { return encodeAcknowledgement(wireMCPError(cause)) })
		return call.result(ctx, payload, err)
	}
}

func EncodeMCPDirectoryReceipt(result mcpapp.DirectoryResult, cause error) ([]byte, error) {
	if cause != nil {
		return encodeAcknowledgement(wireMCPError(cause))
	}
	if result.Saved != nil {
		server, err := presentMCPServer(*result.Saved)
		if err != nil {
			return nil, err
		}
		return encodeStoredOutcome(protocol.OperationResult{Value: &server})
	}
	return encodeStoredOutcome(protocol.OperationResult{Value: &protocol.Removed{ID: result.ID.Key(), RemovedAt: result.RemovedAt}})
}

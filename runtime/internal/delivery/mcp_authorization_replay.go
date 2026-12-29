package delivery

import (
	"context"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (h *handler) replayMCPAuthorization(ctx context.Context, input protocol.MCPServerTarget, call keyedCall) protocol.OperationResult {
	submission := call.workflow()
	payload, err := call.replay.InvokeRecoverable(ctx, call.key, call.fingerprint, call.admit, func(retained bool) error {
		if retained {
			return h.MCP.RecoverAuthorization(call.dispatch(), submission.Receipt)
		}
		server, err := mcpTarget(input)
		if err != nil {
			return err
		}
		return h.MCP.StartAuthorization(ctx, server, submission)
	}, func(cause error) ([]byte, error) {
		return encodeAcknowledgement(wireMCPError(cause))
	})
	return call.result(ctx, payload, err)
}

func EncodeMCPAuthorizationReceipt(attempt mcpapp.AuthorizationAttempt, cause error) ([]byte, error) {
	if cause != nil {
		return encodeAcknowledgement(wireMCPError(cause))
	}
	out, err := presentMCPAuthorization(attempt)
	if err != nil {
		return nil, err
	}
	return encodeStoredOutcome(protocol.OperationResult{Value: &out})
}

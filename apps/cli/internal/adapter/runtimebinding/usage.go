package runtimebinding

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (r *Connection) SessionUsage(ctx context.Context, sessionID string) (protocol.SessionUsage, error) {
	request := protocol.SessionUsageRequest{SessionID: sessionID}
	if err := protocol.ValidateWireTree(request); err != nil {
		return protocol.SessionUsage{}, fmt.Errorf("session usage: %w", err)
	}
	result, err := r.client.GetSessionUsage(ctx, request, r.callOptions())
	if err != nil {
		return protocol.SessionUsage{}, classifyError(err)
	}
	if result == nil {
		return protocol.SessionUsage{}, runtimeContractViolation("session usage returned nil")
	}
	return *result, nil
}

func (r *Connection) Summary(ctx context.Context, request protocol.UsageSummaryRequest) (protocol.UsageSummary, error) {
	if err := protocol.ValidateWireTree(request); err != nil {
		return protocol.UsageSummary{}, fmt.Errorf("usage summary: %w", err)
	}
	result, err := r.client.GetUsageSummary(ctx, request, r.callOptions())
	if err != nil {
		return protocol.UsageSummary{}, classifyError(err)
	}
	if result == nil {
		return protocol.UsageSummary{}, runtimeContractViolation("usage summary returned nil")
	}
	return *result, nil
}

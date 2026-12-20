package runtimebinding

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ReportUsage(ctx context.Context, request protocol.UsageReportRequest) (protocol.UsageReport, error) {
	if err := protocol.ValidateWireTree(request); err != nil {
		return protocol.UsageReport{}, fmt.Errorf("usage report: %w", err)
	}
	result, err := r.client.GetUsageReport(ctx, request, r.callOptions())
	if err != nil {
		return protocol.UsageReport{}, classifyError(err)
	}
	if result == nil {
		return protocol.UsageReport{}, runtimeContractViolation("usage report returned nil")
	}
	return *result, nil
}

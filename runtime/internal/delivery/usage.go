package delivery

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const UsageReport Name = "usage.report"

func registerUsage(registry *Registry) {
	registry.query(MethodMeta{Name: UsageReport, GoName: "GetUsageReport", Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrRangeInvalid.Error()}},
		func(service interface {
			UsageReport(context.Context, protocol.UsageReportRequest) (*protocol.UsageReport, error)
		}, ctx context.Context, request protocol.UsageReportRequest) (*protocol.UsageReport, error) {
			return service.UsageReport(ctx, request)
		})
}

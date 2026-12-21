package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const UsageReport Name = "usage.report"

func registerUsage(registry *Registry) {
	registry.query(MethodMeta{Name: UsageReport, GoName: "GetUsageReport", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrRangeInvalid}},
		(*Handler).UsageReport)
}

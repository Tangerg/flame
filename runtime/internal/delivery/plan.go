package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const planGet Name = "plans.get"

func registerPlan(registry *Registry) {
	registry.query(MethodMeta{
		Name: planGet, GoName: "GetPlan",
		ResultNullable: true, Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrPlanUnavailable},
		CapabilityRules: requires(protocol.FeaturePlan),
	}, (*Handler).GetPlan)
}

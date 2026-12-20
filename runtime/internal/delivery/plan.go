package delivery

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const planGet Name = "plans.get"

func registerPlan(registry *Registry) {
	registry.query(MethodMeta{
		Name: planGet, GoName: "GetPlan",
		ResultNullable: true, Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrPlanUnavailable.Error()},
		CapabilityRules: requires(protocol.FeaturePlan),
	}, func(service interface {
		GetPlan(context.Context, protocol.GetPlanRequest) (*protocol.Plan, error)
	}, ctx context.Context, request protocol.GetPlanRequest) (*protocol.Plan, error) {
		return service.GetPlan(ctx, request)
	})
}

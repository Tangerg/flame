package bootstrap

import (
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

func mustPlanCoordinator(deps sessions.PlanDependencies) *sessions.PlanCoordinator {
	if deps.Workflow == nil {
		deps.Workflow = testsupport.PlanWorkflow{}
	}
	if deps.Invalidations == nil {
		deps.Invalidations = func(invalidation.Notice) {}
	}
	coordinator, err := sessions.NewPlanCoordinator(deps)
	if err != nil {
		panic(err)
	}
	return coordinator
}

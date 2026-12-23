package builtin

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	plandomain "github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type planReviewer interface {
	State(ctx context.Context, sessionID identity.SessionID) (plandomain.Current, error)
	Review(ctx context.Context, proposed plandomain.Document) (string, error)
}

type planWriter interface {
	Author(ctx context.Context, sessionID identity.SessionID, steps []plandomain.Step) (plandomain.Replacement, error)
	Commit(ctx context.Context, sessionID identity.SessionID, next plandomain.Replacement) error
}

type PlanUseCases interface {
	planReviewer
	planWriter
}

type planEnterPolicy interface {
	EnterPlanMode(ctx context.Context, sessionID identity.SessionID) (changed bool, err error)
}

type planExitPolicy interface {
	InPlanMode(ctx context.Context, sessionID identity.SessionID) (bool, error)
	ExitPlanMode(ctx context.Context, sessionID identity.SessionID, revision uint64) (restored approval.Mode, changed bool, err error)
	LeavePlanMode(ctx context.Context, sessionID identity.SessionID) (restored approval.Mode, changed bool, err error)
}

type PlanModePolicy interface {
	planEnterPolicy
	planExitPolicy
}

type PlanTools struct {
	Enter toolcontract.Tool
	Set   toolcontract.Tool
	Exit  toolcontract.Tool
	// UnplannedExit carries the name of Exit: it takes its place in a Session
	// whose Plan no provider can write.
	UnplannedExit toolcontract.Tool
}

func BuildPlan(modes PlanModePolicy, plans PlanUseCases, available func(context.Context) (bool, error)) (PlanTools, error) {
	enter, err := newEnter(modes, available)
	if err != nil {
		return PlanTools{}, fmt.Errorf("plan: build enter_plan_mode: %w", err)
	}
	set, err := newSet(plans)
	if err != nil {
		return PlanTools{}, fmt.Errorf("plan: build set_plan: %w", err)
	}
	exit, err := newExit(modes, plans)
	if err != nil {
		return PlanTools{}, fmt.Errorf("plan: build exit_plan_mode: %w", err)
	}
	unplanned, err := newUnplannedExit(modes)
	if err != nil {
		return PlanTools{}, fmt.Errorf("plan: build exit_plan_mode without a plan: %w", err)
	}
	return PlanTools{Enter: enter, Set: set, Exit: exit, UnplannedExit: unplanned}, nil
}

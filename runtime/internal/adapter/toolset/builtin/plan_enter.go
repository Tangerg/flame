package builtin

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/samber/lo"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

const enterDescription = "Switch this session to read-only Plan mode to investigate and propose a plan before changing anything.\n\n" +
	"Use it when the user asks you to look into, design or plan work first. Plan mode blocks tools that write files, run commands or use the network until the plan is approved. " +
	"Entering needs no approval. Write the plan with set_plan, then ask for approval with exit_plan_mode."

type enterArgs struct{}

type enterer struct {
	modes     planEnterPolicy
	available func(context.Context) (bool, error)
}

func newEnter(modes planEnterPolicy, available func(context.Context) (bool, error)) (toolcontract.Tool, error) {
	if lo.IsNil(modes) || available == nil {
		return nil, fmt.Errorf("%s: Plan mode policy and availability are required", builtincontract.EnterPlanMode)
	}
	return toolcontract.NewFunc[enterArgs, string](
		toolcontract.FuncConfig{Name: string(builtincontract.EnterPlanMode), Description: enterDescription},
		(&enterer{modes: modes, available: available}).enter,
	)
}

func (e *enterer) enter(ctx context.Context, _ enterArgs) (string, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return "", fmt.Errorf("%s: no active session", builtincontract.EnterPlanMode)
	}
	ready, err := e.available(ctx)
	if err != nil {
		return "", err
	}
	if !ready {
		return "", pluginsdk.DefiniteToolFailure(plugin.ErrUnavailable)
	}
	changed, err := e.modes.EnterPlanMode(ctx, sessionID)
	if err != nil {
		return "", err
	}
	if !changed {
		return "The session is already in Plan mode. Keep investigating, and write the plan with set_plan.", nil
	}
	return "Plan mode is on. Tools that write files, run commands or use the network are blocked. Investigate with read-only tools, write the plan with set_plan, then ask for approval with exit_plan_mode.", nil
}

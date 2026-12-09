package builtin

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset/planpresentation"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/samber/lo"

	plandomain "github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var setDescription = fmt.Sprintf("Write the plan for this session's work as an ordered list of steps, shown to the user as a checklist.\n\n"+
	"Use it for work with several steps, and call it again whenever a step starts or finishes or the plan changes. Each call replaces the whole list, so always pass every step; an empty list clears the plan. "+
	"Give each step a short description and a status of `%s`, `%s` or `%s`, with at most one step `%s`. Setting the plan does not change files or Plan mode.",
	plandomain.StatusPending, plandomain.StatusInProgress, plandomain.StatusCompleted, plandomain.StatusInProgress)

type setArgs struct {
	Steps []stepArg `json:"steps" jsonschema_description:"Every step of the plan, in order. Replaces the current plan; an empty list clears it."`
}

type stepArg struct {
	Description string            `json:"description" jsonschema:"minLength=1" jsonschema_description:"Short description of the step, such as Add retry to the upload client."`
	Status      plandomain.Status `json:"status" jsonschema_description:"Progress of the step."`
}

func (s setArgs) steps() []plandomain.Step {
	steps := make([]plandomain.Step, len(s.Steps))
	for index, step := range s.Steps {
		steps[index] = plandomain.Step{Description: step.Description, Status: step.Status}
	}
	return steps
}

type setter struct{ plans planReplacer }

func newSet(plans planReplacer) (toolcontract.Tool, error) {
	if lo.IsNil(plans) {
		return nil, fmt.Errorf("%s: Plan use cases are required", builtincontract.SetPlan)
	}
	return toolcontract.NewFunc[setArgs, string](
		toolcontract.FuncConfig{Name: string(builtincontract.SetPlan), Description: setDescription},
		(&setter{plans: plans}).set,
	)
}

func (s *setter) set(ctx context.Context, args setArgs) (string, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return "", fmt.Errorf("%s: no active session", builtincontract.SetPlan)
	}
	steps := args.steps()
	state, err := s.plans.Replace(ctx, sessionID, steps)
	if errors.Is(err, planworkflow.ErrRefused) {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	if err != nil {
		return "", err
	}
	steps = state.Steps()
	if rendered := planpresentation.Render(steps); rendered != "" {
		return fmt.Sprintf("Plan revision %d:\n%s", state.Revision(), rendered), nil
	}
	return fmt.Sprintf("Plan cleared at revision %d.", state.Revision()), nil
}

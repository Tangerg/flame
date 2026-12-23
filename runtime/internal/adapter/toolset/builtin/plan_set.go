package builtin

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset/planpresentation"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/samber/lo"

	plandomain "github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var setDescription = fmt.Sprintf("Update the checklist the user sees for this session.\n\n"+
	"Use it for work with several steps, and call it again whenever a step starts or finishes or the plan changes. Keep each existing step id from the last result and omit id for new steps. Each call replaces the whole list, so always pass every step; an empty list clears the plan. "+
	"Give each step a short description and a status of `%s`, `%s` or `%s`, with at most one step `%s`. Setting the plan does not change files or Plan mode.",
	plandomain.StatusPending, plandomain.StatusInProgress, plandomain.StatusCompleted, plandomain.StatusInProgress)

type setArgs struct {
	Steps []stepArg `json:"steps" jsonschema_description:"All steps in order, including completed ones. An empty list clears the checklist."`
}

type stepArg struct {
	ID          string            `json:"id,omitempty" jsonschema_description:"The original id of an existing step. Omit for a new step."`
	Description string            `json:"description" jsonschema:"minLength=1" jsonschema_description:"A short action the user can follow, such as Run the upload tests."`
	Status      plandomain.Status `json:"status" jsonschema_description:"Current progress of this step. Only one step can be in progress at a time."`
}

func (s setArgs) steps() []plandomain.Step {
	steps := make([]plandomain.Step, len(s.Steps))
	for index, step := range s.Steps {
		steps[index] = plandomain.Step{ID: step.ID, Description: step.Description, Status: step.Status}
	}
	return steps
}

type setter struct{ plans planWriter }

func newSet(plans planWriter) (toolcontract.Tool, error) {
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
	next, err := s.plans.Author(ctx, sessionID, args.steps())
	if err != nil {
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.SetPlan, err))
	}
	if err := s.plans.Commit(ctx, sessionID, next); err != nil {
		if errors.Is(err, plandomain.ErrRevisionConflict) {
			err = pluginsdk.DefiniteToolFailure(err)
		}
		return "", err
	}
	state := next.State()
	if rendered := planpresentation.Render(state.Document().Steps); rendered != "" {
		return fmt.Sprintf("Plan revision %d:\n%s", state.Revision(), rendered), nil
	}
	return fmt.Sprintf("Plan cleared at revision %d.", state.Revision()), nil
}

package toolset

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/samber/lo"
)

type Interpreter struct {
	plans planStateReader
}

type planStateReader interface {
	State(ctx context.Context, sessionID identity.SessionID) (plan.Current, error)
}

func NewInterpreter(plans planStateReader) (Interpreter, error) {
	if lo.IsNil(plans) {
		return Interpreter{}, errors.New("toolset: Plan state reader is required")
	}
	return Interpreter{plans: plans}, nil
}

func (Interpreter) ShellCommand(ref tool.Ref, rawArguments string) string {
	if !ref.IsBuiltIn(builtincontract.Shell) {
		return ""
	}
	arguments, err := tool.ParseArguments(rawArguments)
	if err != nil {
		return ""
	}
	command, _ := arguments.StringField(string(tool.MatchCommand))
	return command
}

func (i Interpreter) ProjectOutcome(
	ctx context.Context,
	sessionID identity.SessionID, ref tool.Ref,
	succeeded bool,
) (runs.ExecutionFact, error) {
	if !succeeded || !ref.IsBuiltIn(builtincontract.SetPlan) {
		return nil, nil
	}
	current, err := i.plans.State(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("toolset: project Plan replacement: %w", err)
	}
	state, committed := current.State()
	if !committed {
		return nil, errors.New("toolset: successful Plan replacement left no committed state")
	}
	return runs.PlanUpdated{State: state}, nil
}

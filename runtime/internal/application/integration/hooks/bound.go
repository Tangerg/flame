package hooks

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	hookdata "github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
)

// Evaluate returns advice admitted by the provider boundary.
type Evaluate func(context.Context, session.Workspace, hookprovider.Evaluation) (hookprovider.Advice, error)

type Bound struct {
	rules    []hookdata.Hook
	evaluate Evaluate
	report   func(context.Context, string, error)
}

func NewBound(rules []hookdata.Hook, evaluate Evaluate, report func(context.Context, string, error)) (*Bound, error) {
	if evaluate == nil || report == nil {
		return nil, errors.New("hooks: bound rules require an evaluator and a diagnostic sink")
	}
	return &Bound{rules: slices.Clone(rules), evaluate: evaluate, report: report}, nil
}

// A workspace without lifecycle rules still gets a binding, so callers
// never branch on its absence.
func Unbound() *Bound { return &Bound{} }

func (b *Bound) Run(ctx context.Context, directory session.Workspace, in hookdata.Input) (hookdata.CommandDecision, error) {
	if len(b.rules) == 0 {
		return hookdata.CommandDecision{Verdict: hookdata.CommandAllow}, nil
	}
	in.CWD = directory.Path()
	projected, err := in.CommandProjection()
	request := hookprovider.Evaluation{Rules: b.rules, Input: projected}
	if err != nil {
		request.DeclarativeOnly = true
		request.Input = hookdata.Input{Event: in.Event, CWD: in.CWD}
		if in.Tool != nil {
			request.Input.Tool = &hookdata.ToolInput{Name: in.Tool.Name}
		}
		b.report(ctx, "lifecycle event", err)
	}
	advice, err := b.evaluate(ctx, directory, request)
	if err != nil {
		return hookdata.CommandDecision{}, fmt.Errorf("hooks: evaluate %s: %w", in.Event, err)
	}
	for _, issue := range advice.Diagnostics {
		b.report(ctx, issue.Source, errors.New(issue.Message))
	}
	return advice.Decision, nil
}

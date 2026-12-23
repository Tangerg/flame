package sessions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	"github.com/samber/lo"
)

type planStore interface {
	State(ctx context.Context, sessionID identity.SessionID) (plan.Current, error)
	Save(ctx context.Context, sessionID identity.SessionID, replacement plan.Replacement) error
}

// PlanWorkflow separates who writes the next Plan from who presents an existing
// one: a version stays with its author when another provider is selected.
type PlanWorkflow interface {
	PlanAuthor(context.Context) (author plugin.BindingChoice, selected bool, err error)
	AuthorPlan(context.Context, plugin.BindingChoice, planworkflow.Proposal) (planworkflow.Document, error)
	ReviewPlan(context.Context, plugin.BindingChoice, planworkflow.Document) (string, error)
}

type PlanClock func() time.Time

type PlanCoordinator struct {
	store         planStore
	workflow      PlanWorkflow
	now           PlanClock
	invalidations invalidation.Publish
}

type PlanDependencies struct {
	Store         planStore
	Workflow      PlanWorkflow
	Now           PlanClock
	Invalidations invalidation.Publish
}

func NewPlanCoordinator(deps PlanDependencies) (*PlanCoordinator, error) {
	if lo.IsNil(deps.Store) {
		return nil, errors.New("sessions: Plan store is required")
	}
	if deps.Now == nil {
		return nil, errors.New("sessions: Plan clock is required")
	}
	if lo.IsNil(deps.Workflow) {
		return nil, errors.New("sessions: Plan workflow is required")
	}
	if deps.Invalidations == nil {
		return nil, errors.New("sessions: Plan invalidations are required")
	}
	return &PlanCoordinator{store: deps.Store, workflow: deps.Workflow, now: deps.Now, invalidations: deps.Invalidations}, nil
}

func (c *PlanCoordinator) State(ctx context.Context, sessionID identity.SessionID) (plan.Current, error) {
	if err := sessionID.Validate(); err != nil {
		return plan.Current{}, fmt.Errorf("sessions: Plan: %w", err)
	}
	return c.store.State(ctx, sessionID)
}

// Author asks the selected provider for the next version. Only Commit writes it.
func (c *PlanCoordinator) Author(ctx context.Context, sessionID identity.SessionID, steps []plan.Step) (plan.Replacement, error) {
	current, err := c.State(ctx, sessionID)
	if err != nil {
		return plan.Replacement{}, err
	}
	author, selected, err := c.workflow.PlanAuthor(ctx)
	if err != nil {
		return plan.Replacement{}, err
	}
	if !selected {
		return plan.Replacement{}, plugin.ErrUnavailable
	}
	document, err := c.workflow.AuthorPlan(ctx, author, plan.ProposalOf(steps))
	if err != nil {
		return plan.Replacement{}, err
	}
	return c.replacement(current, plan.Document{Author: author, Steps: plan.StepsOf(document.Proposal)})
}

func (c *PlanCoordinator) Commit(ctx context.Context, sessionID identity.SessionID, next plan.Replacement) error {
	if err := c.store.Save(ctx, sessionID, next); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.InSession(invalidation.Plan, sessionID))
	return nil
}

func (c *PlanCoordinator) Review(ctx context.Context, proposed plan.Document) (string, error) {
	document, err := planworkflow.Seal(plan.ProposalOf(proposed.Steps))
	if err != nil {
		return "", err
	}
	return c.workflow.ReviewPlan(ctx, proposed.Author, document)
}

// recorded makes a document from the history current again. Its author already
// decided it, so no provider takes part.
func (c *PlanCoordinator) recorded(current plan.Current, document plan.Document) (*plan.Replacement, error) {
	if !document.Authored() && !current.Document().Authored() {
		return nil, nil
	}
	next, err := c.replacement(current, document)
	if err != nil {
		return nil, err
	}
	return &next, nil
}

func (c *PlanCoordinator) replacement(current plan.Current, document plan.Document) (plan.Replacement, error) {
	next, err := current.Replace(document, c.now())
	if err != nil {
		return plan.Replacement{}, err
	}
	return plan.NewReplacement(current.Version(), next)
}

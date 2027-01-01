package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ForkSpec struct {
	ParentID    identity.SessionID
	FromRunID   identity.RunID
	Destination session.Draft
	Basis       HistoryBasis
}

type ForkResult struct {
	Child    CatalogEntry
	Original ForkOrigin
}

type ForkOrigin struct {
	Owner        string
	SessionID    identity.SessionID
	HistoryID    string
	ThroughRunID identity.RunID
	Runs         []RunCopy
	Items        []ItemCopy
	Plan         bool
}
type RunCopy struct{ Original, Copy identity.RunID }
type ItemCopy struct {
	Original, Copy identity.ItemID
	Request        bool
}

type RunPlanBoundary struct {
	RunID    identity.RunID
	Document plan.Document
}

type ForkMaterial struct {
	HistorySnapshot
	PlanBoundaries []RunPlanBoundary
}

func (m ForkMaterial) planAt(runID identity.RunID) plan.Document {
	for _, boundary := range m.PlanBoundaries {
		if boundary.RunID == runID {
			return boundary.Document
		}
	}
	return plan.Document{}
}

func (s ForkSpec) CheckSource(info Info) error {
	basis, err := info.HistoryBasis()
	if err != nil {
		return err
	}
	if basis != s.Basis {
		return session.ErrRevisionConflict
	}
	return nil
}

func (c *Coordinator) Fork(ctx context.Context, spec ForkSpec, complete operation.Reply[ForkResult]) error {
	fork, err := c.prepareFork(ctx, spec)
	if err != nil {
		return err
	}
	if err := complete(ctx, func(ctx context.Context) (ForkResult, error) {
		child, err := c.writes.ApplyFork(ctx, fork)
		return ForkResult{Child: child, Original: fork.Origin()}, err
	}); err != nil {
		return err
	}
	c.publishFork(fork.material.HistorySnapshot, fork.planReplacement != nil)
	return nil
}

func (c *Coordinator) prepareFork(ctx context.Context, spec ForkSpec) (ForkPlan, error) {
	source, err := c.snapshots.ReadForkMaterial(ctx, spec)
	if err != nil {
		return ForkPlan{}, err
	}
	if err := c.requireProject(ctx, spec.Destination.Project); err != nil {
		return ForkPlan{}, err
	}
	planReplacement, err := c.plan.Replacements.recorded(plan.Current{}, source.planAt(spec.FromRunID))
	if err != nil {
		return ForkPlan{}, err
	}
	child, err := source.Session.Fork(c.newID(), spec.Destination, c.now())
	if err != nil {
		return ForkPlan{}, err
	}
	origin := ForkOrigin{
		Owner: operation.ContentOwner(ctx), SessionID: spec.ParentID, HistoryID: spec.Basis.HistoryID,
		ThroughRunID: spec.FromRunID, Plan: planReplacement != nil,
	}
	parentWorkspace := source.Session.Workspace()
	if err := source.rekey(child, &origin); err != nil {
		return ForkPlan{}, err
	}
	if err := source.ValidateChild(); err != nil {
		return ForkPlan{}, err
	}
	return ForkPlan{
		parentWorkspace: parentWorkspace, basis: spec.Basis, origin: origin,
		material: source, planReplacement: planReplacement,
	}, nil
}

func (c *Coordinator) publishFork(forked HistorySnapshot, hasPlan bool) {
	child := forked.Session.ID()
	c.publishSessionMoved(child)
	if len(forked.Runs) > 0 {
		c.publishRunsMoved(child, forked.Runs)
	}
	if hasPlan {
		c.publishPlanMoved(child)
	}
}

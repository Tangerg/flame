package sessions

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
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

type ForkSource struct {
	Path     string
	Revision uint64
	RunID    identity.RunID
	Runs     int
	Messages int
}

type forkBasis struct {
	material ForkMaterial
	reviewed HistoryBasis
	boundary ForkBoundary
}

func (b forkBasis) source() ForkSource {
	source := b.material.Session
	return ForkSource{Path: source.Workspace().Path(), Revision: source.Revision(),
		RunID: b.boundary.RunID, Runs: len(b.boundary.RunIDs), Messages: len(b.boundary.Messages)}
}

func (c *Coordinator) readForkBasis(ctx context.Context, id identity.SessionID, from identity.RunID) (forkBasis, error) {
	material, err := c.snapshots.ReadForkMaterial(ctx, id)
	if err != nil {
		return forkBasis{}, err
	}
	reviewed, err := material.Info.HistoryBasis()
	if err != nil {
		return forkBasis{}, err
	}
	boundary, err := resolveForkBoundary(material.Messages, runsOf(material.Runs), from)
	return forkBasis{material: material, reviewed: reviewed, boundary: boundary}, err
}

type RunPlanBoundary struct {
	RunID    identity.RunID
	Document plan.Document
}

type ForkMaterial struct {
	Info   Info
	Origin ForkOrigin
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

type ForkBoundary struct {
	Messages []chat.Message
	RunIDs   []identity.RunID
	RunID    identity.RunID
}

func resolveForkBoundary(msgs []chat.Message, runs []run.Run, fromRunID identity.RunID) (ForkBoundary, error) {
	for _, run := range runs {
		if !run.State().IsTerminal() || !run.Lineage().IsRoot() {
			continue
		}
		if count, known := run.MessageMark().Count(); !known || count > len(msgs) {
			return ForkBoundary{}, fmt.Errorf("sessions: terminal run %q has invalid message watermark %s", run.ID(), run.MessageMark())
		}
	}
	boundary, err := transcript.TimelineFromRuns(runs).BoundaryAt(fromRunID)
	if err != nil {
		return ForkBoundary{}, err
	}
	keep, known := boundary.KeepMessageMark.Count()
	if !known {
		return ForkBoundary{}, fmt.Errorf("sessions: fork boundary at %q has no message watermark", boundary.KeepRunID)
	}
	ids, err := transcript.TimelineFromRuns(runs).KeptRuns(fromRunID)
	if err != nil {
		return ForkBoundary{}, err
	}
	return ForkBoundary{
		Messages: cloneSnapshotMessages(msgs[:keep]),
		RunIDs:   ids,
		RunID:    boundary.KeepRunID,
	}, nil
}

func (c *Coordinator) Fork(ctx context.Context, spec ForkSpec, complete operation.Reply[ForkResult]) error {
	basis, err := c.readForkBasis(ctx, spec.ParentID, spec.FromRunID)
	if err != nil {
		return err
	}
	fork, err := c.prepareFork(ctx, spec, basis)
	if err != nil {
		return err
	}
	if err := complete(ctx, func(tx context.Context) (ForkResult, error) {
		child, err := c.writes.ApplyFork(tx, fork)
		return ForkResult{Child: child, Original: fork.Origin()}, err
	}); err != nil {
		return err
	}
	c.publishFork(fork.history, fork.planReplacement != nil)
	return nil
}

func (c *Coordinator) prepareFork(ctx context.Context, spec ForkSpec, basis forkBasis) (ForkPlan, error) {
	source, boundary := basis.material, basis.boundary
	if err := c.requireProject(ctx, spec.Destination.Project); err != nil {
		return ForkPlan{}, err
	}
	if spec.Basis != basis.reviewed {
		return ForkPlan{}, session.ErrRevisionConflict
	}
	planReplacement, err := c.plan.Replacements.recorded(plan.Current{}, source.planAt(boundary.RunID))
	if err != nil {
		return ForkPlan{}, err
	}
	child, err := source.Session.Fork(c.newID(), spec.Destination, c.now())
	if err != nil {
		return ForkPlan{}, err
	}
	forked, err := c.copyForkMaterial(source, child, boundary)
	if err != nil {
		return ForkPlan{}, err
	}
	forked.Origin.Owner = operation.ContentOwner(ctx)
	forked.Origin.Plan = planReplacement != nil
	return newForkPlan(source.Session, basis.reviewed, forked, planReplacement)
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

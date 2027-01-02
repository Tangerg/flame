package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

// Claiming the Session before reading the Run linearizes cancel against
// resume: whichever command owns the Session decides the one durable transition.
func (c *Cancellations) cancelParkedRoot(ctx context.Context, root run.Run, reason string) error {
	releaseSession, ok, err := c.admission.AcquireSession(ctx, root.SessionID())
	if err != nil {
		return err
	}
	if !ok {
		return errRunMoved
	}
	defer releaseSession()

	values, err := c.runs.Tree(ctx, root.ID())
	if err != nil {
		return err
	}
	parked, found := runByID(values, root.ID())
	if !found || parked.State() != run.Waiting {
		return errRunMoved
	}
	pending, found, err := c.interrupts.Get(ctx, root.ID())
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("runs: waiting root run %q has no open interrupt", root.ID())
	}
	tree, err := pending.parkedTree(values)
	if err != nil {
		return fmt.Errorf("runs: end waiting tree %q: %w", pending.Root().RunID, err)
	}
	return c.endParkedTree(ctx, tree, pending, run.Canceled{Detail: reason})
}

func (c *Cancellations) endParkedTree(ctx context.Context, tree activeTree, pending Pending, ending run.Ending) error {
	items, err := c.terminations.OpenItems(ctx, tree.root.SessionID())
	if err != nil {
		return err
	}
	work, err := pending.matchItems(tree.root.SessionID(), indexItems(items))
	if err != nil {
		return fmt.Errorf("runs: end waiting tree %q: %w", tree.root.ID(), err)
	}
	at := treeTime(maps.Values(tree.runsByID))
	change, err := tree.terminate(ctx, c.terminations, ending, at, work, nil)
	if err != nil {
		return err
	}
	if err := c.terminations.CommitParkedTermination(ctx, change); err != nil {
		return err
	}
	change.publish(c.segments.publications.invalidations)
	ref := ExecutorRef{SessionID: tree.root.SessionID(), ExecutorID: pending.record.ExecutorID}
	if err := c.releaseExecutor(ctx, ref); err != nil {
		slog.ErrorContext(ctx, "runs: ended tree keeps its executor", telemetry.RunID(tree.root.ID()), telemetry.Error(err))
	}
	return nil
}

func (c *Cancellations) releaseExecutor(ctx context.Context, ref ExecutorRef) error {
	ctx, cancel := runCleanupContext(ctx)
	defer cancel()
	if err := c.releases.Release(ctx, ref); err != nil && !errors.Is(err, ErrExecutorNotLive) {
		return fmt.Errorf("release executor %q: %w", ref.ExecutorID, err)
	}
	return nil
}

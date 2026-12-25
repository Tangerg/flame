package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

// Claiming the Session before reading the Run linearizes cancel against
// resume: whichever command owns the Session decides the one durable transition.
func (c *Cancellations) cancelParkedRoot(ctx context.Context, root rundomain.Run, reason string) error {
	releaseSession, ok, err := c.admission.AcquireSession(ctx, root.SessionID())
	if err != nil {
		return err
	}
	if !ok {
		return errRunMoved
	}
	defer releaseSession()

	parked, found, err := c.runs.Run(ctx, root.ID())
	if err != nil {
		return err
	}
	if !found || parked.State() != rundomain.Waiting {
		return errRunMoved
	}
	pending, found, err := c.interrupts.Get(ctx, root.ID())
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("runs: waiting root Run %q has no open interrupt", root.ID())
	}
	if err := c.terminations.CommitParkedTermination(
		ctx, root.SessionID(), pending, c.segments.publications.nowUTC(), rundomain.Canceled{Detail: reason},
	); err != nil {
		return err
	}
	if err := c.releaseExecutor(ctx, ExecutorRef{SessionID: root.SessionID(), ExecutorID: pending.ExecutorID}); err != nil {
		slog.ErrorContext(ctx, "runs: canceled Run keeps its executor", telemetry.RunID(root.ID()), telemetry.Error(err))
	}
	return nil
}

func (c *Cancellations) releaseExecutor(ctx context.Context, ref ExecutorRef) error {
	ctx, cancel := runCleanupContext(ctx)
	defer cancel()
	if err := c.releases.Release(ctx, ref); err != nil && !errors.Is(err, ErrExecutorNotLive) {
		return fmt.Errorf("runs: release executor %q: %w", ref.ExecutorID, err)
	}
	return nil
}

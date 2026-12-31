package runs

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

const (
	terminalCommitRetryBase    = 100 * time.Millisecond
	terminalCommitRetryMaximum = 5 * time.Second
)

// Shutdown stops execution. Give a terminal write already in progress
// the same cleanup window as an interrupted tree, or its original outcome
// can be replaced by a synthetic cancellation.
func (s *segmentPump) commitBoundary(events []EventCommit, write func(context.Context) error) error {
	if !slices.ContainsFunc(events, EventCommit.EndsRun) {
		return write(s.ownerCtx)
	}
	ctx := s.ownerCtx
	var cleanup context.CancelFunc
	var delay time.Duration
	var err error
	for {
		if ctx.Err() != nil {
			if cleanup != nil {
				// No second ending can stand in for the one we could not commit.
				s.owner.completionErr = errors.Join(err, context.Cause(ctx))
				return s.owner.completionErr
			}
			ctx, cleanup = runCleanupContext(ctx)
			defer cleanup()
		}
		err = write(ctx)
		// A stale predecessor cannot become current again.
		if err == nil || errors.Is(err, ErrExecutionTreeWriterConflict) || errors.Is(err, ErrExecutionTreeCommitConflict) {
			return err
		}
		if ctx.Err() != nil {
			continue
		}
		if delay == 0 {
			slog.ErrorContext(ctx, "runs: boundary commit failed, retrying", telemetry.SessionID(s.spec.SessionID), telemetry.RunID(s.spec.RunID), telemetry.Error(err))
		}
		delay = min(terminalCommitRetryMaximum, max(terminalCommitRetryBase, 2*delay))
		select {
		case <-time.After(delay):
		case <-ctx.Done():
		}
	}
}

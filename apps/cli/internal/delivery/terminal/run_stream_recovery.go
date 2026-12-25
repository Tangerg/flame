package terminal

import (
	"context"
	"errors"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *runs) followRecoveredSession() {
	sessionID := r.session.current.ID
	r.startFollowing(func(ctx context.Context, lease *operationLease) {
		follower := streamFollower{
			runs: r, ctx: ctx, lease: lease, sessionID: sessionID,
		}
		follower.follow()
	})
}

type streamFollower struct {
	runs      *runs
	ctx       context.Context
	lease     *operationLease
	sessionID string
	open      func(context.Context) (runworkflow.Opening, error)
	opening   streamOpeningObserver
}

func (s *streamFollower) current() bool { return s.runs.tasks.operations.Current(s.lease) }

func (s *streamFollower) run() {
	opening, err := s.open(s.ctx)
	if err != nil {
		s.postOpenFailure(err)
		return
	}
	if s.postOpenAccepted(opening) == followOpenedStream {
		s.follow()
	}
}

// The terminal tracks the selected session, including work admitted by another
// client before our own acknowledgement reached the UI.
func (s *streamFollower) follow() {
	var committed *conversation.SessionSnapshot
	follow := runworkflow.Follow{Source: s.runs.runtime, SessionID: s.sessionID}
	follow.Reconnecting = func(int) {
		_ = s.runs.tasks.deliver(s.ctx, func() {
			if !s.current() {
				return
			}
			committed = nil
			if !s.runs.stopUnconfirmed() {
				s.runs.status.active("reconnecting")
			}
		})
	}
	follow.Update = func(update conversation.SessionUpdate) error {
		var applyErr error
		err := s.runs.tasks.deliver(s.ctx, func() {
			if !s.current() {
				applyErr = context.Canceled
				return
			}
			s.runs.status.reached()
			switch {
			case update.Snapshot != nil:
				var previews *transcriptView
				if committed != nil && committed.Session.Key() == update.Snapshot.Session.Key() {
					previews = s.runs.transcript()
				}
				committed = update.Snapshot
				applyErr = s.runs.sessions.reconcileRunSnapshot(*committed, previews, "")
			case update.Preview != nil && committed != nil:
				delta := update.Preview
				if delta.Channel == protocol.PreviewText && !acceptsTextPreview(*committed, delta.RunID, delta.ItemID) {
					return
				}
				applyErr = s.runs.transcript().preview(*delta)
				if applyErr == nil && delta.Offset == "0" && s.runs.conversation().Phase() == conversation.Running {
					active, _ := s.runs.conversation().CurrentRun()
					s.runs.showRunProgress(active)
				}
			case update.PreviewEnd != nil && committed != nil:
				if s.runs.transcript().hasPreview(update.PreviewEnd.PreviewID) {
					applyErr = s.runs.sessions.reconcileRunSnapshot(*committed, s.runs.transcript(), update.PreviewEnd.PreviewID)
				}
			}
		})
		return errors.Join(err, applyErr)
	}
	if _, err := follow.UntilBoundary(s.ctx); err != nil {
		s.postFailure(err)
		return
	}
	s.finish()
}

func (s *streamFollower) postOpenAccepted(opened runworkflow.Opening) streamOpeningDisposition {
	if s.opening.accepted == nil {
		return followOpenedStream
	}
	disposition := rejectOpenedStream
	err := s.runs.tasks.deliver(s.ctx, func() {
		if !s.current() {
			return
		}
		disposition = s.opening.accepted(opened)
		if !s.current() {
			disposition = rejectOpenedStream
		}
	})
	if err != nil {
		return rejectOpenedStream
	}
	return disposition
}

func (s *streamFollower) finish() {
	_ = s.runs.tasks.deliver(s.ctx, func() {
		if s.runs.tasks.operations.Release(s.lease) {
			s.runs.settleObservedRun()
		}
	})
}

func (s *streamFollower) postFailure(err error) {
	if errors.Is(err, context.Canceled) || s.ctx.Err() != nil {
		return
	}
	_ = s.runs.tasks.deliver(s.ctx, func() {
		if s.runs.tasks.operations.Release(s.lease) {
			s.runs.fail(err)
		}
	})
}

func (s *streamFollower) postOpenFailure(err error) {
	if errors.Is(err, context.Canceled) || s.ctx.Err() != nil {
		return
	}
	_ = s.runs.tasks.deliver(s.ctx, func() {
		if !s.runs.tasks.operations.Release(s.lease) {
			return
		}
		if s.opening.rejected != nil {
			err = s.opening.rejected(err)
			if err == nil {
				return
			}
		}
		s.runs.fail(err)
	})
}

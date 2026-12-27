package terminal

import (
	"context"
	"errors"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *runs) followRecoveredSession() {
	sessionID := r.session.Info.ID
	r.startFollowing(func(ctx context.Context, lease *operationLease) {
		streamFollower{runs: r, ctx: ctx, lease: lease, sessionID: sessionID}.follow()
	})
}

type streamFollower struct {
	runs      *runs
	ctx       context.Context
	lease     *operationLease
	sessionID string
}

func (s streamFollower) current() bool { return s.runs.tasks.operations.Current(s.lease) }

func (s streamFollower) open(opening streamOpening) {
	admitted, err := opening.send(s.ctx)
	switch {
	case err != nil:
		s.end(func() error { return opening.rejected(err) })
		return
	case admitted.Retired:
		s.end(opening.retired)
		return
	}
	if err := s.runs.tasks.deliver(s.ctx, func() {
		if s.current() {
			opening.accepted(admitted)
		}
	}); err != nil || !s.current() {
		return
	}
	s.follow()
}

// end gives the stream back before it goes on with the result.
func (s streamFollower) end(apply func() error) {
	if s.ctx.Err() != nil {
		return
	}
	_ = s.runs.tasks.deliver(s.ctx, func() {
		if s.runs.tasks.operations.Release(s.lease) {
			s.runs.fail(apply())
		}
	})
}

// The terminal tracks the selected session, including work admitted by another
// client before our own acknowledgement reached the UI.
func (s streamFollower) follow() {
	attached := false
	follow := runworkflow.Follow{Source: s.runs.runtime, SessionID: s.sessionID}
	follow.Reconnecting = func(int) {
		_ = s.runs.tasks.deliver(s.ctx, func() {
			if !s.current() {
				return
			}
			attached = false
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
				view := *update.Snapshot
				var previews *transcriptView
				if attached && s.runs.session.Info.Key() == view.Info.Key() {
					previews = s.runs.transcript()
					if previews.readingHistory() {
						view = view.WithEarlier(s.runs.session.History())
					}
				}
				attached = true
				applyErr = s.runs.sessions.reconcileRunSnapshot(view, previews, "")
			case update.Preview != nil && attached:
				delta := update.Preview
				if delta.Channel == protocol.PreviewText && !acceptsTextPreview(s.runs.session.View, delta.RunID, delta.ItemID) {
					return
				}
				applyErr = s.runs.transcript().preview(*delta)
				if applyErr == nil && delta.Offset == "0" && s.runs.session.running() {
					active, _ := s.runs.session.currentRun()
					s.runs.showRunProgress(active)
				}
			case update.PreviewEnd != nil && attached:
				if s.runs.transcript().hasPreview(update.PreviewEnd.PreviewID) {
					applyErr = s.runs.sessions.reconcileRunSnapshot(s.runs.session.View, s.runs.transcript(), update.PreviewEnd.PreviewID)
				}
			}
		})
		return errors.Join(err, applyErr)
	}
	_, err := follow.UntilBoundary(s.ctx)
	s.end(func() error {
		if err == nil {
			s.runs.settleObservedRun()
		}
		return err
	})
}

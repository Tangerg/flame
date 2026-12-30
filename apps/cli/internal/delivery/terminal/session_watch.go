package terminal

import (
	"context"
	"errors"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Stay on the selected Session while idle, while answering a request and
// across successive Runs. Only attaching another Session replaces this worker.
func (l *sessionLifecycle) watchSession(observed conversation.Observation, stop context.CancelFunc) {
	id := observed.Snapshot.Info.ID
	watch := runworkflow.Watch{Open: func(ctx context.Context) (conversation.Observation, error) { return l.runtime.ObserveSession(ctx, id) }, Updates: observed.Updates}
	l.tasks.operations.Go(sessionWatchOperation, func(ctx context.Context, lease *operationLease) {
		defer stop()
		disconnect := context.AfterFunc(ctx, stop)
		defer disconnect()
		watch.Reconnecting = func() {
			_ = l.tasks.deliver(ctx, func() {
				if l.tasks.operations.Current(lease) && l.session.running() && !l.runs.stopUnconfirmed() {
					l.status.active("reconnecting")
				}
			})
		}
		for event, err := range watch.Events(ctx) {
			if !l.deliverSessionEvent(ctx, lease, event, err) {
				return
			}
		}
	})
}

// The source stays live until a destination opens. A change that would
// replace the Session context must wait since installation cancels its tasks.
func (l *sessionLifecycle) deliverSessionEvent(ctx context.Context, lease *operationLease, event conversation.SessionEvent, failure error) bool {
	for {
		var pending <-chan struct{}
		err := l.tasks.deliver(ctx, func() {
			if !l.tasks.operations.Current(lease) {
				return
			}
			var update conversation.SessionUpdate
			if failure == nil {
				l.status.reached()
				update, failure = event.Resolve(l.session.View)
			}
			missing := errors.Is(failure, conversation.ErrNotFound)
			replace := update.Snapshot != nil && l.session.replacedBy(*update.Snapshot)
			if missing || replace {
				pending = l.tasks.operations.pending(sessionChangeOperation)
				if pending != nil {
					return
				}
			}
			switch {
			case missing:
				l.replaceDeletedSession()
				return
			case replace:
				failure = l.installSnapshot(*update.Snapshot)
			case failure == nil:
				failure = l.presentSessionUpdate(update, event.Snapshot != nil)
			}
			if failure != nil {
				l.runs.fail(failure)
			}
		})
		if err != nil || ctx.Err() != nil {
			return false
		}
		if pending == nil {
			return failure == nil
		}
		select {
		case <-ctx.Done():
			return false
		case <-pending:
		}
	}
}

func (l *sessionLifecycle) presentSessionUpdate(event conversation.SessionUpdate, reset bool) error {
	// Until the watch identifies our Start, another client's previews
	// cannot belong under the local echo.
	if l.session.starting && (event.Preview != nil || event.PreviewEnd != nil) {
		return nil
	}
	transcript := l.root.currentTranscript()
	switch {
	case event.Preview != nil:
		delta := event.Preview
		if delta.Channel == protocol.PreviewText && !acceptsTextPreview(l.session.View, delta.RunID, delta.ItemID) {
			return nil
		}
		if err := transcript.preview(*delta); err != nil {
			return err
		}
		if delta.Offset == "0" && l.session.running() {
			active, _ := l.session.currentRun()
			l.runs.showRunProgress(active)
		}
		return nil
	case event.PreviewEnd != nil:
		if transcript.hasPreview(event.PreviewEnd.PreviewID) {
			return l.reconcileRunSnapshot(l.session.View, transcript, event.PreviewEnd.PreviewID, time.Time{})
		}
		return nil
	}
	view := *event.Snapshot
	var observed time.Time
	if reset {
		l.tasks.operations.Cancel(earlierMessagesOperation)
		if transcript.readingHistory() {
			view = view.WithLoadedHistory(l.session.View)
		}
		transcript = nil
	} else {
		observed = time.Now()
	}
	if err := l.presentSessionChange(view, transcript, observed); err != nil {
		return err
	}
	l.finishRelease()
	return nil
}

func (l *sessionLifecycle) presentSessionChange(view conversation.View, previews *transcriptView, observed time.Time) error {
	previous := l.session
	sameTurn := previous.Info.LastRootID() == view.Info.LastRootID() && previous.Info.ActiveRootID == view.Info.ActiveRootID
	if previous.starting && !l.runs.openingVisible(view) {
		// Keep the echo, but a competing turn ends the cleared screen.
		previous.cleared = previous.cleared && sameTurn
		l.adopt(view)
		return nil
	}
	// Preserve local notices, the cleared screen and partially filled forms
	// when only Session metadata changed.
	if !previous.running() && sameTurn &&
		(previous.cleared || previous.SamePage(view)) {
		l.adopt(view)
		l.runs.drainQueue()
		return nil
	}
	finished := previous.busy() || previous.Info.LastRootID() != view.Info.LastRootID()
	if err := l.reconcileRunSnapshot(view, previews, "", observed); err != nil {
		return err
	}
	resolved := l.steering.follow()
	if (finished || resolved) && !l.session.busy() {
		l.runs.settleObservedRun()
	}
	return nil
}

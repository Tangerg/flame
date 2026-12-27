package terminal

import (
	"context"
	"errors"
	"reflect"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Stay on the selected Session while idle, while answering a request and
// across successive Runs. Only attaching another Session replaces this worker.
func (l *sessionLifecycle) watchSession(observed conversation.Observation, stop context.CancelFunc) {
	watch := runworkflow.Watch{Source: l.runtime, SessionID: observed.Snapshot.Info.ID, Updates: observed.Updates}
	l.tasks.operations.Go(sessionWatchOperation, func(ctx context.Context, lease *operationLease) {
		defer stop()
		disconnect := context.AfterFunc(ctx, stop)
		defer disconnect()
		watch.Reconnecting = func() {
			_ = l.tasks.deliver(ctx, func() {
				if l.tasks.operations.Current(lease) && l.state.running() && !l.runs.stopUnconfirmed() {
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

// Starts and answers can take effect before their replies arrive. The
// watch must keep delivering both Run progress and changes of requests.
func (l *sessionLifecycle) deliverSessionEvent(ctx context.Context, lease *operationLease, event conversation.SessionEvent, failure error) bool {
	for {
		var pending <-chan struct{}
		err := l.tasks.deliver(ctx, func() {
			if !l.tasks.operations.Current(lease) {
				return
			}
			pending = l.tasks.operations.pending(sessionChangeOperation, pendingRunRecoveryOperation)
			if pending == nil && l.root.currentTranscript().echoed {
				pending = l.tasks.operations.pending(inputPreparationOperation)
			}
			if pending != nil {
				return
			}
			if errors.Is(failure, conversation.ErrNotFound) {
				l.state.missing = true
				l.startSessionInWorkspace(l.state.Workspace.Path)
				return
			}
			if failure == nil {
				l.status.reached()
				failure = l.applySessionEvent(event)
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

func (l *sessionLifecycle) applySessionEvent(event conversation.SessionEvent) error {
	// Until the watch identifies our Start, another client's previews
	// cannot belong under the local echo.
	if l.state.starting && (event.Preview != nil || event.PreviewEnd != nil) {
		return nil
	}
	transcript := l.root.currentTranscript()
	switch {
	case event.Preview != nil:
		delta := event.Preview
		if delta.Channel == protocol.PreviewText && !acceptsTextPreview(l.state.View, delta.RunID, delta.ItemID) {
			return nil
		}
		if err := transcript.preview(*delta); err != nil {
			return err
		}
		if delta.Offset == "0" && l.state.running() {
			active, _ := l.state.currentRun()
			l.runs.showRunProgress(active)
		}
		return nil
	case event.PreviewEnd != nil:
		if transcript.hasPreview(event.PreviewEnd.PreviewID) {
			return l.reconcileRunSnapshot(l.state.View, transcript, event.PreviewEnd.PreviewID)
		}
		return nil
	}
	update, err := event.Resolve(l.state.View)
	if err != nil {
		return err
	}
	view := *update.Snapshot
	if event.Snapshot != nil {
		l.tasks.operations.Cancel(earlierMessagesOperation)
		transcript = nil
	}
	if l.state.Info.Key() != view.Info.Key() || l.state.Workspace != view.Workspace {
		return l.installSnapshot(view)
	}
	if err := l.presentSessionChange(view, transcript); err != nil {
		return err
	}
	if l.afterRelease != nil && !view.Session().Held() {
		proceed := l.afterRelease
		l.afterRelease = nil
		proceed()
	}
	return nil
}

func (l *sessionLifecycle) presentSessionChange(view conversation.View, previews *transcriptView) error {
	previous := &l.state
	sameTurn := previous.Info.LastRootID == view.Info.LastRootID && previous.Info.ActiveRootID == view.Info.ActiveRootID
	if previous.starting && !l.runs.openingVisible(view) {
		// Keep the echo, but a competing turn ends the cleared screen.
		previous.cleared = previous.cleared && sameTurn
		l.adopt(view)
		return nil
	}
	// Preserve local notices, the cleared screen and partially filled forms
	// when only Session metadata changed.
	if !previous.running() && sameTurn &&
		(previous.cleared || reflect.DeepEqual(previous.Items, view.Items) && reflect.DeepEqual(previous.Requests, view.Requests)) {
		l.adopt(view)
		l.runs.drainQueue()
		return nil
	}
	finished := previous.busy() || previous.Info.LastRootID != view.Info.LastRootID
	if err := l.reconcileRunSnapshot(view, previews, ""); err != nil {
		return err
	}
	resolved := l.steering.follow()
	if (finished || resolved) && !l.state.busy() {
		l.runs.settleObservedRun()
	}
	return nil
}

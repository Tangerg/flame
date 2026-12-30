package run

import (
	"context"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// RunSource opens the complete admitted tree and follows it in the same history.
type RunSource interface {
	ObserveRun(context.Context, protocol.RunAdmission) (conversation.Observation, error)
}

// Watch starts with an already opened stream or opens one with a fresh
// view. A lost transport never decides how a Run ended or resends a command.
type Watch struct {
	Open         func(context.Context) (conversation.Observation, error)
	Updates      iter.Seq2[conversation.SessionEvent, error]
	Reconnecting func()
}

func (w Watch) Events(ctx context.Context) iter.Seq2[conversation.SessionEvent, error] {
	return func(yield func(conversation.SessionEvent, error) bool) {
		failures := 0
		updates := w.Updates
		for {
			watchCtx, cancel := context.WithCancel(ctx)
			var err error
			if updates == nil {
				var observed conversation.Observation
				observed, err = w.Open(watchCtx)
				if err == nil {
					if !yield(conversation.SessionEvent{Snapshot: &observed.Snapshot}, nil) {
						cancel()
						return
					}
					updates = observed.Updates
				}
			}
			if err == nil {
				err = conversation.ErrDisconnected
				for event, streamErr := range updates {
					if streamErr != nil {
						err = streamErr
						break
					}
					if !yield(event, nil) {
						cancel()
						return
					}
					failures = 0
				}
			}
			cancel()
			updates = nil
			if ctx.Err() != nil {
				yield(conversation.SessionEvent{}, context.Cause(ctx))
				return
			}
			failures++
			delay, again, policyErr := retry.ReconnectDelay(failures, err)
			if policyErr != nil {
				yield(conversation.SessionEvent{}, policyErr)
				return
			}
			if !again {
				yield(conversation.SessionEvent{}, err)
				return
			}
			if w.Reconnecting != nil {
				w.Reconnecting()
			}
			if err := retry.Wait(ctx, delay); err != nil {
				yield(conversation.SessionEvent{}, err)
				return
			}
		}
	}
}

// A command follows its own root until that Run ends or asks for input.
type Follow struct {
	Source    RunSource
	Admission protocol.RunAdmission
	Update    func(conversation.RunUpdate) error
}

func (f Follow) UntilBoundary(ctx context.Context) (*conversation.RunView, error) {
	var view conversation.View
	watch := Watch{Open: func(ctx context.Context) (conversation.Observation, error) {
		return f.Source.ObserveRun(ctx, f.Admission)
	}}
	for event, err := range watch.Events(ctx) {
		if err != nil {
			return nil, err
		}
		update, err := event.Resolve(view)
		if err != nil {
			return nil, err
		}
		if update.Snapshot == nil {
			if err := f.Update(conversation.RunUpdate{Preview: update.Preview, PreviewEnd: update.PreviewEnd}); err != nil {
				return nil, err
			}
			continue
		}
		view = *update.Snapshot
		snapshot := view.ForRun(f.Admission.RunID)
		if snapshot == nil {
			return nil, fmt.Errorf("%w: %s", conversation.ErrNotFound, f.Admission.RunID)
		}
		if err := f.Update(conversation.RunUpdate{Snapshot: snapshot}); err != nil || snapshot.Root.Status != protocol.RunStatusRunning {
			return snapshot, err
		}
	}
	return nil, conversation.ErrDisconnected
}

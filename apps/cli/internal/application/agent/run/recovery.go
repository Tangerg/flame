package run

import (
	"context"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Observer interface {
	ObserveSession(context.Context, string) (conversation.Observation, error)
	LoadHistory(context.Context, conversation.View) (conversation.View, error)
}

// Watch starts with an already opened stream or opens one with a fresh
// view. A lost transport never decides how a Run ended or resends a command.
type Watch struct {
	Source       Observer
	SessionID    string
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
				observed, err = w.Source.ObserveSession(watchCtx, w.SessionID)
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
	Source    Observer
	Admission protocol.RunAdmission
	Update    func(conversation.SessionUpdate) error
}

func (f Follow) UntilBoundary(ctx context.Context) (conversation.View, error) {
	var view conversation.View
	watch := Watch{Source: f.Source, SessionID: f.Admission.SessionID}
	for event, err := range watch.Events(ctx) {
		if err != nil {
			return conversation.View{}, err
		}
		update, err := event.Resolve(view)
		if err != nil {
			return view, err
		}
		done := false
		if update.Snapshot != nil {
			view = *update.Snapshot
			if view.Info.Key() != f.Admission.SessionKey {
				return conversation.View{}, fmt.Errorf("session history changed while following run %s: %w", f.Admission.RunID, protocol.ErrHistoryChanged)
			}
			current, ok := view.RunByID(f.Admission.RunID)
			if !ok && view.Items.NextCursor != "" || ok && current.Status != protocol.RunStatusRunning && !view.HasWhole(current) {
				view, err = f.Source.LoadHistory(ctx, view)
				if err != nil {
					return conversation.View{}, err
				}
				current, ok = view.RunByID(f.Admission.RunID)
				update.Snapshot = &view
			}
			if !ok {
				return view, fmt.Errorf("%w: %s", conversation.ErrNotFound, f.Admission.RunID)
			}
			done = current.Status != protocol.RunStatusRunning
		}
		if err := f.Update(update); done || err != nil {
			return view, err
		}
	}
	return conversation.View{}, conversation.ErrDisconnected
}

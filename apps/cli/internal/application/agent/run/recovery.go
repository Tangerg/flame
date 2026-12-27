package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Observer interface {
	ObserveSession(context.Context, string) (conversation.Observation, error)
	LoadHistory(context.Context, conversation.View) (conversation.View, error)
}

type Follow struct {
	Source       Observer
	SessionID    string
	RootRunID    string
	Update       func(conversation.SessionUpdate) error
	Reconnecting func(int)
}

// A watch only transports state. Its EOF never decides the outcome of a run.
// Reconnect by replacing the committed baseline, without resending the command.
func (f Follow) UntilBoundary(ctx context.Context) (conversation.View, error) {
	failures := 0
	for {
		watchCtx, cancel := context.WithCancel(ctx)
		observed, err := f.Source.ObserveSession(watchCtx, f.SessionID)
		if err == nil {
			var last conversation.View
			apply := func(update conversation.SessionUpdate) (bool, error) {
				done := false
				if snapshot := update.Snapshot; snapshot != nil {
					if snapshot.Info.ID != f.SessionID {
						return false, errors.New("watch returned another session")
					}
					if f.RootRunID != "" {
						current, ok := snapshot.RunByID(f.RootRunID)
						if !ok && snapshot.Items.NextCursor != "" || ok && current.Status != protocol.RunStatusRunning && !snapshot.HasWhole(current) {
							full, err := f.Source.LoadHistory(watchCtx, *snapshot)
							if err != nil {
								return false, err
							}
							snapshot, update.Snapshot = &full, &full
							current, ok = snapshot.RunByID(f.RootRunID)
						}
						if !ok {
							return false, fmt.Errorf("%w: %s", conversation.ErrNotFound, f.RootRunID)
						}
						done = current.Status != protocol.RunStatusRunning
					} else {
						active, ok := snapshot.ActiveRun()
						done = !ok || active.Status != protocol.RunStatusRunning
					}
					last = *snapshot
				}
				return done, f.Update(update)
			}
			done, applyErr := apply(conversation.SessionUpdate{Snapshot: &observed.Snapshot})
			if done || applyErr != nil {
				cancel()
				return last, applyErr
			}
			for update, streamErr := range observed.Updates {
				if streamErr != nil {
					err = streamErr
					break
				}
				done, applyErr = apply(update)
				if done || applyErr != nil {
					cancel()
					return last, applyErr
				}
				failures = 0
			}
			if err == nil {
				err = conversation.ErrDisconnected
			}
		}
		cancel()
		if ctx.Err() != nil {
			return conversation.View{}, context.Cause(ctx)
		}
		failures++
		delay, again, policyErr := retry.ReconnectDelay(failures, err)
		if policyErr != nil {
			return conversation.View{}, policyErr
		}
		if !again {
			return conversation.View{}, err
		}
		if f.Reconnecting != nil {
			f.Reconnecting(failures)
		}
		if err := retry.Wait(ctx, delay); err != nil {
			return conversation.View{}, err
		}
	}
}

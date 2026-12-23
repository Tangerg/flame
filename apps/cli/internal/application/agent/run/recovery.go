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
	ReadSessionTranscript(context.Context, string) (conversation.SessionSnapshot, error)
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
func (f Follow) UntilBoundary(ctx context.Context) (conversation.SessionSnapshot, error) {
	failures := 0
	rebuildingGap := false
	for {
		watchCtx, cancel := context.WithCancel(ctx)
		observed, err := f.Source.ObserveSession(watchCtx, f.SessionID)
		if err == nil {
			var last conversation.SessionSnapshot
			apply := func(update conversation.SessionUpdate) (bool, error) {
				done := false
				if snapshot := update.Snapshot; snapshot != nil {
					if snapshot.Session.ID != f.SessionID {
						return false, errors.New("watch returned another session")
					}
					if f.RootRunID != "" {
						current, ok := snapshot.RunByID(f.RootRunID)
						if snapshot.BeforeItems != "" && (!ok || current.Status != protocol.RunStatusRunning) {
							full, err := f.Source.ReadSessionTranscript(watchCtx, f.SessionID)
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
				if update.Snapshot != nil {
					rebuildingGap = false
				}
				failures = 0
			}
			if err == nil {
				err = conversation.ErrDisconnected
			}
		}
		cancel()
		if ctx.Err() != nil {
			return conversation.SessionSnapshot{}, context.Cause(ctx)
		}
		if errors.Is(err, conversation.ErrSessionGap) && !rebuildingGap {
			rebuildingGap = true
			if f.Reconnecting != nil {
				f.Reconnecting(1)
			}
			continue
		}
		failures++
		delay, again, policyErr := retry.ReconnectDelay(failures, err)
		if policyErr != nil {
			return conversation.SessionSnapshot{}, policyErr
		}
		if !again {
			return conversation.SessionSnapshot{}, err
		}
		if f.Reconnecting != nil {
			f.Reconnecting(failures)
		}
		if err := retry.Wait(ctx, delay); err != nil {
			return conversation.SessionSnapshot{}, err
		}
	}
}

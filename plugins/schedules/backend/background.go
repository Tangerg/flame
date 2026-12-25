package main

import (
	"context"
	"log/slog"
	"time"
)

func (r *runs) work(ctx context.Context) {
	r.advance(ctx, time.Now())
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			r.advance(ctx, now)
		}
	}
}

// advance captures what has become due and then continues every pending firing.
func (r *runs) advance(ctx context.Context, now time.Time) {
	changed, err := r.claim(ctx, now)
	if err != nil {
		report(ctx, "capture due schedules", err)
	}
	pending, err := r.store.Pending(ctx)
	if err != nil {
		report(ctx, "read pending firings", err)
	}
	for _, version := range pending {
		if ctx.Err() != nil {
			return
		}
		firing, err := r.start(ctx, version)
		if err != nil {
			report(ctx, "start a run", err)
			continue
		}
		if _, waits := firing.Pending(); !waits {
			changed = true
		}
	}
	if changed {
		if err := r.setup.Announce(ctx, r.source); err != nil {
			report(ctx, "announce changed schedules", err)
		}
	}
}

func (r *runs) claim(ctx context.Context, now time.Time) (claimed bool, err error) {
	err = r.db.RunInTx(ctx, func(ctx context.Context) error {
		due, err := r.store.Due(ctx, now)
		if err != nil {
			return err
		}
		for _, scheduled := range due {
			invocation, err := r.setup.BackgroundInvocation()
			if err != nil {
				return err
			}
			firing, next, err := scheduled.Fire(now, invocation)
			if err != nil {
				return err
			}
			// A clock that was set back names an occurrence again.
			_, fired, err := r.store.Firing(ctx, firing.Version())
			if err == nil && !fired {
				err = r.store.Capture(ctx, firing)
			}
			if err == nil {
				err = r.store.Update(ctx, next)
			}
			if err != nil {
				return err
			}
			claimed = true
		}
		return nil
	})
	return claimed && err == nil, err
}

func report(ctx context.Context, operation string, err error) {
	if ctx.Err() == nil {
		slog.ErrorContext(ctx, "schedules: background work failed", "operation", operation, "error", err)
	}
}

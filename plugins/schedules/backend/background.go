package main

import (
	"context"
	"log/slog"
	"time"
)

func (s *scheduler) work(ctx context.Context) {
	s.advance(ctx, time.Now())
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.advance(ctx, now)
		}
	}
}

// advance captures what has become due and then continues every pending firing.
func (s *scheduler) advance(ctx context.Context, now time.Time) {
	changed, err := s.claim(ctx, now)
	if err != nil {
		report(ctx, "capture due schedules", err)
	}
	pending, err := s.store.Pending(ctx)
	if err != nil {
		report(ctx, "read pending firings", err)
	}
	for _, version := range pending {
		if ctx.Err() != nil {
			return
		}
		firing, err := s.settle(ctx, version)
		if err != nil {
			report(ctx, "settle a firing", err)
			continue
		}
		if _, waits := firing.Captured(); !waits {
			changed = true
		}
	}
	if changed {
		if err := s.setup.Announce(ctx, s.source); err != nil {
			report(ctx, "announce changed schedules", err)
		}
	}
}

func (s *scheduler) claim(ctx context.Context, now time.Time) (claimed bool, err error) {
	err = s.db.RunInTx(ctx, func(ctx context.Context) error {
		due, err := s.store.Due(ctx, now)
		if err != nil {
			return err
		}
		for _, scheduled := range due {
			invocation, err := s.setup.BackgroundInvocation()
			if err != nil {
				return err
			}
			firing, next, err := scheduled.Fire(now, invocation)
			if err != nil {
				return err
			}
			// A clock that was set back names an occurrence again.
			_, fired, err := s.store.Firing(ctx, firing.Version())
			if err == nil && !fired {
				err = s.store.Capture(ctx, firing)
			}
			if err == nil {
				err = s.store.Update(ctx, next)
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

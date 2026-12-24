package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type scheduleScanner struct {
	server scheduleServer
	host   remoteRuns
	setup  backend.Setup
	target framecall.Target
}

func newScheduleScanner(server scheduleServer, host remoteRuns, setup backend.Setup) (*scheduleScanner, error) {
	invocation, err := setup.BackgroundInvocation()
	if err != nil {
		return nil, err
	}
	return &scheduleScanner{server: server, host: host, setup: setup, target: invocation.Target}, nil
}

func (b *scheduleScanner) run(ctx context.Context) {
	b.scan(ctx, time.Now())
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-timer.C:
			b.scan(ctx, now)
		}
	}
}

func (b *scheduleScanner) scan(lifetime context.Context, now time.Time) {
	invocation, err := b.setup.BackgroundInvocation()
	if err != nil {
		report(lifetime, "caller admission", err)
		return
	}
	ctx, err := framecall.WithInvocation(lifetime, invocation)
	if err != nil {
		report(lifetime, "caller admission", err)
		return
	}
	requests, err := b.server.scanner.Scan(ctx, now, invocation, b.host.scope)
	if err != nil {
		report(lifetime, "private scan", err)
		return
	}
	if len(requests) > 0 {
		defer func() {
			if err := b.host.Notify(ctx, contribution); err != nil {
				report(lifetime, "read invalidation", err)
			}
		}()
	}
	for _, request := range requests {
		if lifetime.Err() != nil {
			return
		}
		if request.Invocation().Target != b.target {
			report(lifetime, "captured target", errors.New("schedules: capture belongs to another installation"))
			continue
		}
		calling, err := framecall.WithInvocation(lifetime, request.Invocation())
		if err == nil {
			err = b.resumeCaptured(calling, request)
		}
		if err != nil {
			report(lifetime, "original Run admission", err)
		}
	}
}

func report(lifetime context.Context, stage string, err error) {
	if lifetime.Err() == nil {
		slog.ErrorContext(lifetime, "schedules: background operation failed", "stage", stage, "error", err)
	}
}

func (b *scheduleScanner) resumeCaptured(ctx context.Context, request schedule.RunRequest) error {
	switch run := request.(type) {
	case schedule.ManualRun:
		command, err := pluginstorage.ResumeCommand[schedule.RunReference](ctx, b.server.db, wire.RunNow, run.CommandID())
		if err != nil {
			return err
		}
		var item wire.ItemInput
		if err := command.Input().Decode(&item); err != nil {
			return err
		}
		if item.ID != run.ScheduleID() {
			return errors.New("schedules: original manual input differs from capture")
		}
		_, err = b.host.dispatchManual(ctx, b.server.store, run, command)
		return err
	case schedule.Occurrence:
		ref, err := b.host.admit(ctx, run)
		// A pending occurrence holds back the next one, so only a host that may
		// admit the same one later keeps it pending.
		if problem, refused := hostRefusal(err); refused && !admitsLater(problem) {
			return errors.Join(err, b.server.store.RefuseOccurrence(ctx, run, problem.Code))
		}
		if err != nil {
			return err
		}
		return b.server.store.AcceptOccurrence(ctx, run, ref)
	default:
		return errors.New("schedules: unknown firing")
	}
}

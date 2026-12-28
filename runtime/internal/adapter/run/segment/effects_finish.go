package segment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/samber/lo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	checkpointMaintenance   = "checkpoint"
	waitingNotificationTask = "waiting_notification"
	stoppedNotificationTask = "stopped_notification"
)

type checkpoints interface {
	Snapshot(ctx context.Context, sessionID identity.SessionID, workspace session.Workspace, runID identity.RunID) error
}

type taskLauncher interface {
	Start(parent context.Context, task func(context.Context)) bool
}

type lifecycleNotifier interface {
	NotifyWaiting(ctx context.Context, sessionID identity.SessionID, workspace session.Workspace) error
	NotifyStopped(ctx context.Context, sessionID identity.SessionID, workspace session.Workspace, outcome runoutcome.Kind) error
}

type FinalizerConfig struct {
	Checkpoints   checkpoints
	Notifications lifecycleNotifier
	Tasks         taskLauncher
}

type Finalizer struct {
	checkpoints   checkpoints
	notifications lifecycleNotifier
	tasks         taskLauncher
}

var _ runs.SegmentFinalizer = (*Finalizer)(nil)

func NewFinalizer(cfg FinalizerConfig) (*Finalizer, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{"checkpoints", cfg.Checkpoints},
		{"lifecycle notifier", cfg.Notifications},
		{"task launcher", cfg.Tasks},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("segment: %s are required", required.name)
		}
	}
	return &Finalizer{
		checkpoints:   cfg.Checkpoints,
		notifications: cfg.Notifications,
		tasks:         cfg.Tasks,
	}, nil
}

// The checkpoint is a sequencing fence: admission stays held until it completes so
// a following run cannot write into this run's snapshot.
func (f *Finalizer) Finish(ctx context.Context, fin runs.Finish) error {
	ctx = executionctx.WithSessionScope(ctx, fin.SessionID, fin.Workspace)
	var errs []error
	// The stop hook may write files that do not belong to this Run's checkpoint.
	if !fin.Parked() && !fin.Workspace.Empty() {
		if err := observeFinish(ctx, fin, checkpointMaintenance, func(ctx context.Context) error {
			return f.snapshot(ctx, fin.SessionID, fin.Workspace, fin.RunID)
		}); err != nil {
			errs = append(errs, err)
		}
	}
	if err := f.launchLifecycleNotification(ctx, fin); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// A notification observes the committed Segment boundary and may outlive its executor.
func (f *Finalizer) launchLifecycleNotification(ctx context.Context, fin runs.Finish) error {
	operation := waitingNotificationTask
	notify := func(ctx context.Context) error {
		return f.notifications.NotifyWaiting(ctx, fin.SessionID, fin.Workspace)
	}
	if outcome, terminal := fin.Outcome(); terminal {
		operation = stoppedNotificationTask
		notify = func(ctx context.Context) error {
			return f.notifications.NotifyStopped(ctx, fin.SessionID, fin.Workspace, outcome)
		}
	}
	if !f.tasks.Start(ctx, func(ctx context.Context) {
		if err := observeFinish(ctx, fin, operation, notify); err != nil {
			slog.WarnContext(ctx, "segment: lifecycle notification failed", telemetry.RunID(fin.RunID), telemetry.Error(err))
		}
	}) {
		return fmt.Errorf("segment: %s for Run %q was rejected during shutdown", operation, fin.RunID)
	}
	return nil
}

func observeFinish(ctx context.Context, fin runs.Finish, operation string, maintenance func(context.Context) error) error {
	return observeMaintenance(ctx, fin.SessionID, fin.RunID, operation, maintenance, attribute.Bool("run.parked", fin.Parked()))
}

func observeMaintenance(
	ctx context.Context,
	sessionID identity.SessionID,
	runID identity.RunID,
	operation string,
	maintenance func(context.Context) error,
	facts ...attribute.KeyValue,
) error {
	ctx, span := otel.Tracer(instrumentationName).Start(ctx, "run segment maintenance",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(append(facts,
			telemetry.RunIDKey.String(runID.String()),
			telemetry.SessionIDKey.String(sessionID.String()),
			attribute.String("maintenance.operation", operation),
		)...),
	)
	defer span.End()
	err := maintenance(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return err
}

func (f *Finalizer) snapshot(ctx context.Context, sessionID identity.SessionID, workspace session.Workspace, runID identity.RunID) error {
	if err := f.checkpoints.Snapshot(ctx, sessionID, workspace, runID); err != nil {
		return fmt.Errorf("segment: snapshot workspace for run %q: %w", runID, err)
	}
	return nil
}

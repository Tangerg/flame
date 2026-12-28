package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

type maintenanceQueue interface {
	DueMaintenance(context.Context) (run.CompletedWork, bool, error)
	SettleMaintenance(context.Context, identity.RunID) error
}

// RunMaintenance tells plugins about completed root Runs, one Run after the
// other. A Run stays due until every enabled maintainer was told, and a repeated
// notice only learns how the first one ended.
type RunMaintenance struct {
	commands *CommandCalls
	queue    maintenanceQueue
	contract *plugincontract.Capability
	complete frame.TypedMethod[runmaintenance.CompletedRun, struct{}]
	due      chan struct{}
}

func NewRunMaintenance(commands *CommandCalls, queue maintenanceQueue) (*RunMaintenance, error) {
	if commands == nil || lo.IsNil(queue) {
		return nil, errors.New("run maintenance: command routing and the queue of completed Runs are required")
	}
	contract, err := runmaintenance.Contract()
	if err != nil {
		return nil, err
	}
	complete, err := runmaintenance.CompleteMethod()
	if err != nil {
		return nil, err
	}
	return &RunMaintenance{commands: commands, queue: queue, contract: contract, complete: complete, due: make(chan struct{}, 1)}, nil
}

// Wake tells the worker that a Run may have completed.
func (m *RunMaintenance) Wake() {
	select {
	case m.due <- struct{}{}:
	default:
	}
}

func (m *RunMaintenance) RunWorker(ctx context.Context) {
	for {
		if err := m.drain(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "runtime: completed Runs still await their maintenance", telemetry.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-m.due:
		}
	}
}

func (m *RunMaintenance) drain(ctx context.Context) error {
	for {
		work, due, err := m.queue.DueMaintenance(ctx)
		if err != nil || !due {
			return err
		}
		if err := m.maintain(ctx, work); err != nil {
			return err
		}
		if err := m.queue.SettleMaintenance(ctx, work.RunID); err != nil {
			return err
		}
	}
}

// maintain leaves a failed maintainer behind, because the others own their work.
func (m *RunMaintenance) maintain(ctx context.Context, work run.CompletedWork) error {
	maintainers, err := plugins.EnabledContributions(ctx, m.commands.installations, m.contract)
	if err != nil {
		return err
	}
	for _, maintainer := range maintainers {
		err := m.tell(ctx, maintainer, work)
		if ctx.Err() != nil {
			return frame.ContextError(ctx)
		}
		if err != nil {
			slog.ErrorContext(ctx, "runtime: a plugin did not maintain a completed Run", telemetry.RunID(work.RunID),
				telemetry.Error(fmt.Errorf("%s/%s: %w", maintainer.Installation, maintainer.Contribution, err)))
		}
	}
	return nil
}

func (m *RunMaintenance) tell(ctx context.Context, maintainer plugin.ContributionSource, work run.CompletedWork) error {
	// The provider calls made meanwhile are attributed to the Session.
	ctx = executionctx.WithSessionScope(ctx, work.SessionID, session.Workspace{})
	ctx = operation.Start(ctx, extension.Automatic, m.complete.Method().Name(),
		work.RunID.String()+"/"+maintainer.Installation.String()+"/"+maintainer.Contribution.String())
	_, err := invokeResolvedCommand(ctx, m.commands, m.complete, runmaintenance.CompletedRun{
		RunID: work.RunID.String(), SessionID: work.SessionID.String(), FinishedAt: work.FinishedAt,
		ToolCalls: work.ToolCalls, Compacted: work.Compacted,
	}, boundTo(maintainer))
	return err
}

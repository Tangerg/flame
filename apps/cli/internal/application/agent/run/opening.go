package run

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Opening struct {
	SessionID string
	RootRunID string
}

type OpeningSource interface {
	commandLedger
	PrepareStart(context.Context, authoring.RunStartParameters) (protocol.StartTarget, error)
	StartRun(context.Context, authoring.StartRun) (protocol.Started, error)
	RespondRun(context.Context, conversation.RespondRun) (protocol.Responded, error)
}

func (a admission) opening(sessionID, rootID string) (Opening, error) {
	if sessionID != "" && a.sessionID != sessionID || rootID != "" && a.rootID != rootID {
		return Opening{}, fmt.Errorf("%w: command resolved to another run", authoring.ErrCommandOutcomeUnknown)
	}
	if a.retired {
		return Opening{}, conversation.ErrOpeningRetired
	}
	return Opening{SessionID: a.sessionID, RootRunID: a.rootID}, nil
}

func OpenPendingStart(ctx context.Context, source OpeningSource, store *workbench.Store, pending workbench.PendingRun, policy mutation.ReplayPolicy) (Opening, error) {
	if store == nil {
		return Opening{}, workbench.ErrUnavailable
	}
	if pending.Dispatch == nil {
		return Opening{}, fmt.Errorf("queued prompt %q has no dispatch", pending.EntryID)
	}
	request, err := store.ReplayStart(pending.Command.QueueKey(), pending.Command.CommandID)
	if err != nil {
		return Opening{}, err
	}
	return start(ctx, source, request, pending.Dispatch.Replay, policy)
}

// WithdrawStart keeps a prompt from starting unless its Run already exists.
func WithdrawStart(ctx context.Context, source OpeningSource, pending workbench.PendingRun, policy mutation.ReplayPolicy) (Opening, error) {
	if pending.Dispatch == nil {
		return Opening{}, fmt.Errorf("queued prompt %q has no dispatch", pending.EntryID)
	}
	a, err := startIntent(pending.Command.CommandID, pending.Dispatch.Replay).withdraw(ctx, source, policy)
	if err != nil {
		return Opening{}, err
	}
	return a.opening(pending.Command.SessionID, "")
}

func startIntent(key authoring.CommandID, guard authoring.ReplayGuard) command {
	return command{method: "runs.start", key: key, guard: guard}
}

func responseIntent(key authoring.CommandID, guard authoring.ReplayGuard) command {
	return command{method: "runs.respond", key: key, guard: guard}
}

func start(ctx context.Context, source OpeningSource, request authoring.StartRun, guard authoring.ReplayGuard, policy mutation.ReplayPolicy) (Opening, error) {
	a, err := startIntent(request.CommandID, guard).deliver(ctx, source, policy, func(ctx context.Context) (admission, error) {
		value, err := source.StartRun(ctx, request)
		return admission{sessionID: value.SessionID, rootID: value.RunID, itemID: value.UserItemID}, err
	})
	if err != nil {
		return Opening{}, err
	}
	return a.opening(request.Target.SessionID, "")
}

// WithdrawResume keeps saved answers from reaching the Run unless it already
// has them.
func WithdrawResume(ctx context.Context, source OpeningSource, pending workbench.PendingResume, policy mutation.ReplayPolicy) (Opening, error) {
	a, err := responseIntent(pending.CommandID, pending.Replay).withdraw(ctx, source, policy)
	if err != nil {
		return Opening{}, err
	}
	return a.opening(pending.Decisions[0].Interrupt.Target().SessionID, pending.RunID)
}

func OpenPendingResume(ctx context.Context, source OpeningSource, store *workbench.Store, pending workbench.PendingResume, policy mutation.ReplayPolicy) (Opening, error) {
	if store == nil {
		return Opening{}, workbench.ErrUnavailable
	}
	if err := store.DispatchReady(); err != nil {
		return Opening{}, err
	}
	return respond(ctx, source, pending.Command(), pending.Replay, policy)
}

func respond(ctx context.Context, source OpeningSource, answer conversation.RespondRun, guard authoring.ReplayGuard, policy mutation.ReplayPolicy) (Opening, error) {
	if err := answer.Validate(); err != nil {
		return Opening{}, err
	}
	target := answer.Decisions[0].Interrupt.Target()
	a, err := responseIntent(answer.CommandID, guard).deliver(ctx, source, policy, func(ctx context.Context) (admission, error) {
		value, err := source.RespondRun(ctx, answer)
		return admission{sessionID: target.SessionID, rootID: value.RootRunID}, err
	})
	if err != nil {
		return Opening{}, err
	}
	return a.opening(target.SessionID, target.RootRunID)
}

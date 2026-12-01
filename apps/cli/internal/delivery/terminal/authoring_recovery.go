package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

func pendingInputIssue(key authoring.CommandID, err error) error {
	return fmt.Errorf("unconfirmed · /retry-input %s · %w", key, err)
}

// Explicit retry keeps the user's original command, target and reviewed answers.
func (a *app) retryInput(key string) error {
	key = strings.TrimSpace(key)
	id := a.runs.session.current.ID
	if pending, ok := a.workbench.PendingSteer(id); ok && string(pending.CommandID()) == key {
		if a.steering.deliverPending(pending) {
			return nil
		}
		return steerRunOperation.busy()
	}
	if pending, ok := a.workbench.PendingResume(id); ok && string(pending.Command.CommandID) == key {
		if a.operations.Active(resumeRecoveryOperation) {
			return resumeRecoveryOperation.busy()
		}
		review, err := restoreInterruptReview(pending.Interrupts, pending.Command.Answers)
		if err != nil {
			return err
		}
		a.prompts.adopt(review)
		a.runs.deliverInterruptResume(review, pending.Command)
		return nil
	}
	if pending, ok := a.queue.Head(id); ok && pending.Dispatch != nil && string(pending.Command.CommandID) == key && pending.Cancellation() == nil {
		if a.operations.Active(pendingRunRecoveryOperation) {
			return pendingRunRecoveryOperation.busy()
		}
		if a.runs.startQueuedRun(pending, "retrying original input") {
			return nil
		}
		return errors.New("original input could not start")
	}
	return errors.New("no pending input with that command ID in this session")
}

func (r *runs) restoreSessionOutbox() {
	r.restorePendingResume()
	r.restorePendingRuns()
}

func (r *runs) restorePendingRuns() {
	r.syncQueue()
	head, found := r.queue.Head(r.session.current.ID)
	if !found {
		return
	}
	if head.Dispatch == nil {
		if !r.execution.conversation.Busy() {
			r.drainQueue()
		}
		return
	}
	if !r.replayPolicy.SameStore(head.Dispatch.Replay) {
		r.fail(errors.New("recover pending run: command belongs to another runtime"))
		return
	}
	if head.Cancellation() != nil {
		r.reconcileCanceledStart(head)
		return
	}
	r.reconcilePendingRun(head)
}

func (r *runs) restorePendingResume() {
	pending, ok := r.workbench.PendingResume(r.session.current.ID)
	if !ok {
		return
	}
	if !r.replayPolicy.SameStore(pending.Replay) {
		r.fail(errors.New("recover interrupt decisions: command belongs to another runtime"))
		return
	}
	r.reconcilePendingResume(pending)
}

func (r *runs) reconcilePendingResume(pending workbench.PendingResume) {
	command := pending.Command
	r.tasks.operations.GoSession(resumeRecoveryOperation, func(ctx context.Context, lease operationLease) {
		_, err := runworkflow.RecoverPendingResume(ctx, r.runtime, pending, r.replayPolicy)
		if context.Cause(ctx) != nil {
			return
		}
		_ = r.tasks.deliver(ctx, func() {
			if !r.tasks.operations.Current(lease) || !r.tasks.operations.Release(lease) {
				return
			}
			if err == nil || errors.Is(err, conversation.ErrOpeningRetired) {
				r.settleAcknowledgedResume(command.CommandID)
				return
			}
			if mutation.OutcomeUnknown(err) {
				r.report(workbenchResumeOutbox, pendingInputIssue(command.CommandID, err))
				return
			}
			err = errors.Join(err, r.workbench.RetirePendingResume(r.session.current.ID, command.CommandID))
			r.link.message("reconcile earlier interrupt delivery: " + err.Error())
		})
	})
}

func sameInterrupts(left, right []conversation.Interrupt) bool {
	if len(left) != len(right) {
		return false
	}
	for index, item := range left {
		switch typed := item.(type) {
		case conversation.Approval:
			other, ok := right[index].(conversation.Approval)
			if !ok || !typed.Equal(other) {
				return false
			}
		case conversation.Question:
			other, ok := right[index].(conversation.Question)
			if !ok || !typed.Equal(other) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (r *runs) reconcilePendingRun(pending workbench.PendingRun) {
	command := pending.Command
	r.tasks.operations.GoSession(pendingRunRecoveryOperation, func(ctx context.Context, lease operationLease) {
		_, err := runworkflow.RecoverPendingStart(ctx, r.runtime, pending, r.replayPolicy)
		if context.Cause(ctx) != nil {
			return
		}
		_ = r.tasks.deliver(ctx, func() {
			if !r.tasks.operations.Current(lease) || r.link.terminalClosed() || r.session.current.ID != command.SessionID ||
				!r.tasks.operations.Release(lease) {
				return
			}
			switch {
			case err == nil || errors.Is(err, conversation.ErrOpeningRetired):
				err = r.retireQueuedCommand(command.SessionID, command.CommandID)
			case mutation.OutcomeUnknown(err):
				r.report(workbenchRunOutbox, pendingInputIssue(command.CommandID, err))
				return
			default:
				err = fmt.Errorf("reconcile pending run: %w", err)
			}
			if err != nil {
				r.link.message(err.Error())
			}
		})
	})
}

package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var (
	errSessionRequiredForPrompt = errors.New("open a session before sending a prompt")
	errRunFirst                 = errors.New("finish or stop the current run first")
)

type sessionChange struct {
	baseline    workbench.Draft
	stopOpening context.CancelFunc
	receipt     *sessionChangeReceipt
}

func (c *sessionChange) acknowledgement() string {
	if c.receipt == nil || c.receipt.evident {
		return ""
	}
	return c.receipt.summary()
}

type sessionChangeText struct {
	wording
	// The opened page shows an evident change without an acknowledgement.
	evident bool
}

type sessionChangeReceipt struct {
	title   string
	action  string
	evident bool
}

func (r sessionChangeReceipt) summary() string {
	if title := statusLineText(r.title); title != "" {
		return r.action + format.Separator + title
	}
	return r.action
}

type sessionChangeKind uint8

const (
	editSession sessionChangeKind = iota
	attachSession
)

func (l *sessionLifecycle) runSessionMutation(text sessionChangeText, kind sessionChangeKind, command func(context.Context) (protocol.Session, error)) {
	if !l.beginSessionChange(text.do, kind) {
		return
	}
	l.runSessionChangeStep(text.doing, command, func(committed protocol.Session, err error) {
		if err != nil {
			warnFailed(l.status, text.do, err)
			l.finishSessionChange()
			return
		}
		receipt := &sessionChangeReceipt{title: committed.Title, action: text.done, evident: text.evident}
		l.session.change.receipt = receipt
		l.openSession(committed.ID, receipt.summary()+" · opening")
	})
}

// The pending watch belongs to this navigation until activation succeeds.
// Then it follows the destination, independent of the task that opened it.
func (l *sessionLifecycle) openSession(id, doing string) {
	ctx, stop := context.WithCancel(l.tasks.operations.ctx)
	l.session.change.stopOpening = stop
	read := retry.UntilReached(func(ctx context.Context) (openedSession, error) {
		return openTerminalSession(ctx, l.runtime, l.workbench, id, "")
	})
	l.runSessionChangeStep(doing, func(context.Context) (openedSession, error) {
		return read(ctx)
	}, func(opened openedSession, err error) {
		if err == nil {
			err = l.installSnapshot(opened.Snapshot)
		}
		if err != nil {
			stop()
			if receipt := l.session.change.receipt; receipt != nil {
				l.status.warn(receipt.summary() + " · could not open it: " + err.Error())
			} else {
				warnFailed(l.status, "open the session", err)
			}
		} else {
			l.watchSession(opened.Observation, stop)
			if len(opened.unconfirmed) != 0 {
				l.status.warn(strings.Join(opened.unconfirmed, format.Separator))
			}
		}
		l.finishSessionChange()
	})
}

func (l *sessionLifecycle) runSessionChange[T any](text wording, kind sessionChangeKind, work func(context.Context) (T, error), apply func(T) error) {
	if !l.beginSessionChange(text.do, kind) {
		return
	}
	l.runSessionChangeStep(text.doing, work, func(result T, err error) {
		if err == nil {
			err = apply(result)
		}
		if err != nil {
			warnFailed(l.status, text.do, err)
		}
		l.finishSessionChange()
	})
}

func (l *sessionLifecycle) beginSessionChange(action string, kind sessionChangeKind) bool {
	if kind == editSession && l.runs.observing() {
		l.status.warn(errRunFirst.Error())
		return false
	}
	if err := l.runs.detachBlocker(); err != nil {
		l.status.warn(err.Error())
		return false
	}
	if l.tasks.operations.Active(sessionChangeOperation) {
		l.status.warn(sessionChangeOperation.busy().Error())
		return false
	}
	l.tasks.operations.Cancel(runtimeStatusOperation)
	l.sessions.dismissCatalog()
	baseline, err := l.composer.unsentDraft()
	if err != nil {
		warnFailed(l.status, action, err)
		return false
	}
	if err := l.composer.saveDraft(baseline); err != nil {
		l.report(workbenchDraft, err)
		warnFailed(l.status, action, fmt.Errorf("the draft cannot be saved: %w", err))
		return false
	}
	l.report(workbenchDraft, nil)
	// Only user edits may move to the destination. A returned instruction
	// belongs to the source, even if it arrives while the draft is empty.
	l.tasks.operations.Cancel(steerReadOperation)
	l.session.change = &sessionChange{baseline: baseline}
	return true
}

func (l *sessionLifecycle) finishSessionChange() {
	l.session.change = nil
	l.steering.follow()
}

// The queue and its instructions can follow a Run in the background.
// Starts, cancellations and decisions still need the attached session.
func (r *runs) detachBlocker() error {
	if r.session.missing {
		if _, steering := r.workbench.PendingSteer(r.session.Info.ID); steering || r.queue.Sending(r.session.Info.ID) {
			return errors.New("wait for the last prompt to be accounted for")
		}
		return nil
	}
	if r.stopUnconfirmed() {
		return errors.New("wait until the run has stopped")
	}
	if r.tasks.operations.Active(inputPreparationOperation) || r.execution.opening != nil {
		return errors.New("wait for the current input to be accepted")
	}
	if !r.observing() {
		return nil
	}
	// Leaving cancels the delivery read. The original session settles its
	// instructions in the background before it can start another Run.
	if r.sending() || r.session.runID() == "" ||
		r.tasks.operations.BlocksRunAdmissionExcept(steerReadOperation) {
		return errors.New("wait for the current run action to finish")
	}
	return nil
}

func (l *sessionLifecycle) runSessionChangeStep[T any](doing string, work func(context.Context) (T, error), apply func(T, error)) {
	settle := func(result T, err error) {
		l.status.tell("")
		apply(result, err)
	}
	if !l.tasks.announcing(l.status, doing).sessionSettlement(sessionChangeOperation, work, settle) {
		var zero T
		settle(zero, sessionChangeOperation.busy())
	}
}

func (l *sessionLifecycle) cancelSessionChange() bool {
	if !l.tasks.operations.Cancel(sessionChangeOperation) {
		return false
	}
	if stop := l.session.change.stopOpening; stop != nil {
		stop()
	}
	if receipt := l.session.change.receipt; receipt == nil {
		l.status.tell("stopped waiting for the session change")
	} else {
		l.status.tell(receipt.summary() + " · not opened")
	}
	l.finishSessionChange()
	l.runs.drainQueue()
	return true
}

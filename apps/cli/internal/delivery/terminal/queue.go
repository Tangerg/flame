package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	attachmentNoun = "attachment"
	promptNoun     = "prompt"
)

const (
	queueMinWidth = 28
	queueMaxRows  = 3
)

var errQueuedPromptDispatching = errors.New("queued prompt is already being sent")

type queueView struct {
	theme    kit.Theme
	snapshot authoring.QueueSnapshot
}

func newQueueView(theme kit.Theme) *queueView {
	return &queueView{theme: theme}
}

func (q *queueView) Set(snapshot authoring.QueueSnapshot) {
	q.snapshot = snapshot
}

func (q *queueView) HeightForWidth(width int) int {
	if width < queueMinWidth || len(q.snapshot.Waiting()) == 0 {
		return 0
	}
	return min(len(q.snapshot.Waiting())+1, queueMaxRows)
}

func (a *app) queuePanel() scene.Element {
	type queueFrame struct {
		session *sessionContextLease
		rows    []authoring.QueueEntryID
	}
	type queueTarget struct {
		session *sessionContextLease
		entry   authoring.QueueEntryID
	}
	var shown scene.Snapshot[queueFrame]
	return scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(a.queueView.HeightForWidth),
		Paint: func(frame scene.Frame) {
			// The open drawer lists the same prompts just below.
			if a.queueEditor.dialog.Open() {
				return
			}
			var shortcut string
			if !a.prompts.parked() {
				shortcut = firstKey(a.keys.application, manageQueue)
			}
			rows := a.queueView.draw(frame.View, shortcut)
			shown.Stage(frame, queueFrame{a.lifecycle.state.context, rows})
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			target, _ := event.Read(&shown, func(panel queueFrame) queueTarget {
				target := queueTarget{session: panel.session}
				if i := mouse.Pos.Y - 1; i >= 0 && i < len(panel.rows) {
					target.entry = panel.rows[i]
				}
				return target
			})
			if !a.lifecycle.state.context.current(target.session) || a.prompts.parked() {
				return event.Result(true)
			}
			if target.entry != "" {
				a.queueEditor.editWaiting(target.entry)
			} else {
				a.queueEditor.ShowQueue()
			}
			return event.Result(true)
		},
	})
}

func (q *queueView) draw(view grid.View, shortcut string) []authoring.QueueEntryID {
	width, height := view.Size()
	waiting := q.snapshot.Waiting()
	if width < queueMinWidth || height <= 0 || len(waiting) == 0 {
		return nil
	}
	header := text.Of(fmt.Sprintf("%d queued", len(waiting)), q.theme.Strong)
	var hint text.Line
	if shortcut != "" {
		hints := hintTheme(q.theme)
		hint = append(text.Of(shortcut, hints.Accent), text.Of(" manage", hints.Muted)...)
	}
	kit.Split{Start: header, End: hint}.Draw(view)

	capacity := height - 1
	visible := min(capacity, len(waiting))
	if len(waiting) > capacity && capacity > 1 {
		visible--
	}
	rows := make([]authoring.QueueEntryID, visible)
	for index := range visible {
		entry := waiting[index]
		rows[index] = entry.ID
		label := fmt.Sprintf("%d. %s", index+1, statusLineText(queueEntryLabel(entry)))
		text.Of(label, q.theme.Muted).Truncate(max(width-contentGutter, 1), q.theme.Glyphs.Ellipsis).Draw(view, contentGutter, index+1)
	}
	if visible < capacity && visible < len(waiting) {
		remaining := len(waiting) - visible
		view.Text(contentGutter, visible+1, fmt.Sprintf("%s %d more", q.theme.Glyphs.Ellipsis, remaining), q.theme.Subtle)
	}
	return rows
}

func queueEntryLabel(entry authoring.QueueEntry) string {
	label := strings.TrimSpace(entry.Message.Text)
	if line, _, ok := strings.Cut(label, "\n"); ok {
		label = strings.TrimSpace(line)
	}
	attachments := len(entry.Message.Attachments)
	if label == "" && attachments > 0 {
		label = "@" + entry.Message.Attachments[0].Name
		attachments--
	}
	if attachments > 0 {
		label += format.Separator + countedNoun(attachments, attachmentNoun)
	}
	return label
}

// A multi-line prompt looks like any other row, so it names what the row hides.
func queueEntryRest(entry authoring.QueueEntry) string {
	if more := strings.Count(strings.TrimSpace(entry.Message.Text), "\n"); more > 0 {
		return "+" + countedNoun(more, "line")
	}
	return ""
}

func countedNoun(count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, noun)
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

func (r *runs) enqueueDeferredPrompt() {
	r.composer.replaceDraft(authoring.Message{})
	snapshot := r.syncQueue()
	label := "queued follow-up"
	if r.runtimeChangeBlocksRunAdmission() {
		label = "queued behind runtime change"
	}
	r.link.message(fmt.Sprintf("%s · %d waiting", label, len(snapshot.Waiting())))
}

func (r *runs) drainQueue() bool {
	if r.link.terminalClosed() {
		return false
	}
	if _, dispatching := r.queue.Dispatching(r.session.current.ID); dispatching {
		if r.runAdmissionBlocked() || r.execution.opening == nil ||
			r.tasks.operations.Active(pendingRunRecoveryOperation) {
			return false
		}
		opening := r.execution.opening
		if err := r.attemptQueuedDispatchSettlement(opening.SessionID, opening.CommandID); err != nil {
			r.reportQueuedDispatchSettlementFailure(opening.SessionID, opening.CommandID, err)
			return false
		}
	}
	if r.runAdmissionBlocked() || r.session.current.Sealed() || r.tasks.operations.Active(pendingRunRecoveryOperation) {
		return false
	}
	pending, ok := r.queue.BeginDispatch(r.session.current.ID)
	if !ok {
		return false
	}
	r.syncQueue()
	if !r.startQueuedRun(pending, "starting") {
		r.queue.ReleasePreparation(r.session.current.ID)
		r.syncQueue()
		return false
	}
	return true
}

func (r *runs) attemptQueuedDispatchSettlement(sessionID string, commandID authoring.CommandID) error {
	retired, err := r.queue.SettleDispatch(sessionID, commandID)
	if err != nil {
		return err
	}
	r.releaseObservedOpening()
	r.presentQueuedRetirement(retired)
	return nil
}

func (r *runs) retireQueuedCommand(sessionID string, commandID authoring.CommandID) error {
	retired, err := r.queue.Retire(sessionID, commandID)
	if err != nil {
		return err
	}
	r.presentQueuedRetirement(retired)
	return nil
}

func (r *runs) presentQueuedRetirement(retired bool) {
	if !retired {
		return
	}
	r.report(workbenchRunOutbox, nil)
	r.syncQueue()
}

func (r *runs) settleQueuedDispatch(sessionID string, commandID authoring.CommandID) {
	if r.tasks.operations.Active(pendingRunSettlementOperation) {
		return
	}
	if err := r.attemptQueuedDispatchSettlement(sessionID, commandID); err != nil {
		r.reportQueuedDispatchSettlementFailure(sessionID, commandID, err)
	}
}

func (r *runs) queuedDispatchCanceling() bool {
	return r.queue.DispatchCanceling(r.session.current.ID)
}

func (r *runs) reportQueuedDispatchSettlementFailure(sessionID string, commandID authoring.CommandID, err error) {
	if errors.Is(err, workbench.ErrDispatchCanceling) {
		return
	}
	r.report(workbenchRunOutbox, err)
	r.link.message("could not settle acknowledged run start: " + err.Error())
	r.retryQueuedDispatchSettlement(sessionID, commandID)
}

func (r *runs) retryQueuedDispatchSettlement(sessionID string, commandID authoring.CommandID) {
	r.retryAuthoringSettlement(
		pendingRunSettlementOperation,
		func() error { return r.attemptQueuedDispatchSettlement(sessionID, commandID) },
		r.finishAuthoringSettlementRecovery,
	)
}

func (r *runs) retryCanceledRuntimeOwnership(runID string, commandID authoring.CommandID) {
	r.retryAuthoringSettlement(
		ownershipSettlementOperation,
		func() error { return r.retireCanceledRuntimeOwnership(runID, commandID) },
		func() { r.finishCanceledRuntimeOwnershipRecovery(runID, commandID) },
	)
}

func (r *runs) retryAuthoringSettlement(slot operationSlot, settle func() error, finish func()) {
	if settle == nil || r.tasks.operations.Active(slot) {
		return
	}
	sessionID := r.session.current.ID
	r.tasks.operations.GoSessionSettlement(slot, func(ctx context.Context, lease *operationLease) {
		for failures := 1; ; failures++ {
			if err := runtimeRecoveryBackoff.Wait(ctx, failures); err != nil {
				return
			}
			completed := false
			if err := r.tasks.deliver(ctx, func() {
				if !r.tasks.operations.Current(lease) || r.link.terminalClosed() || r.session.current.ID != sessionID {
					return
				}
				if settle() != nil || !r.tasks.operations.Release(lease) {
					return
				}
				completed = true
				if finish != nil {
					finish()
				}
			}); err != nil || completed {
				return
			}
		}
	})
}

// A canceled ownership retry may outlive the queue drain that starts the next
// run. It must only clear the opening identity it originally owned; otherwise
// a late local disk recovery could detach the successor's lifecycle.
func (r *runs) finishCanceledRuntimeOwnershipRecovery(runID string, commandID authoring.CommandID) {
	if r.execution.opening != nil && r.execution.opening.RunID == runID && r.execution.opening.CommandID == commandID {
		r.execution.opening = nil
	}
	r.report(workbenchCancellationOwnership, nil)
	r.finishAuthoringSettlementRecovery()
}

func (r *runs) finishAuthoringSettlementRecovery() {
	if r.runAdmissionBlocked() || r.drainQueue() {
		return
	}
	if r.execution.conversation.Outcome().Kind != "" {
		r.settleCurrentRunStatus()
		r.syncAnimation()
	}
}

func (r *runs) queueSendBlocked() error {
	if r.tasks.operations.Active(sessionChangeOperation) {
		return sessionChangeOperation.busy()
	}
	if r.session.freshness == sessionMissing {
		return errSessionRequiredForPrompt
	}
	if !r.blocksAdmission() && r.runtimeChangeBlocksRunAdmission() {
		return errors.New("wait for the pending runtime change before sending a queued prompt")
	}
	return nil
}

func (r *runs) dispatchPromoted() error {
	if r.blocksAdmission() {
		r.cancel()
		return nil
	}
	if !r.drainQueue() {
		return errors.New("queued prompt could not be dispatched")
	}
	return nil
}

func (r *runs) syncQueue() authoring.QueueSnapshot {
	return r.queueEditor.sync()
}

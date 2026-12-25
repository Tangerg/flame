package terminal

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"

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
	// steering holds what the current Run has not read yet.
	steering []authoring.Message
}

func newQueueView(theme kit.Theme) *queueView {
	return &queueView{theme: theme}
}

func (q *queueView) Set(snapshot authoring.QueueSnapshot) {
	q.snapshot = snapshot
}

func (q *queueView) SetSteering(messages []authoring.Message) { q.steering = messages }

func (q *queueView) HeightForWidth(width int) int {
	if width < queueMinWidth {
		return 0
	}
	return q.steeringRows() + q.waitingRows()
}

func (q *queueView) steeringRows() int { return min(len(q.steering), 1) }

func (q *queueView) waitingRows() int {
	waiting := len(q.snapshot.Waiting())
	if waiting > 1 {
		return min(waiting+1, queueMaxRows)
	}
	return waiting
}

// heading counts what waits above the composer.
func (q *queueView) heading() string {
	var parts []string
	if len(q.steering) > 0 {
		parts = append(parts, q.steeringLabel())
	}
	if waiting := len(q.snapshot.Waiting()); waiting > 0 {
		parts = append(parts, fmt.Sprintf("%d queued", waiting))
	}
	return strings.Join(parts, format.Separator)
}

func (q *queueView) steeringLabel() string {
	if len(q.steering) > 1 {
		return fmt.Sprintf("%d steering", len(q.steering))
	}
	return "steering"
}

type queueRow struct {
	entry authoring.QueueEntryID
	area  image.Rectangle
}

func (a *app) queuePanel() scene.Element {
	type queueFrame struct {
		session *sessionContextLease
		rows    []queueRow
	}
	type queueTarget struct {
		session *sessionContextLease
		entry   authoring.QueueEntryID
	}
	var shown scene.Snapshot[queueFrame]
	return scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(a.queueView.HeightForWidth),
		Paint: func(frame scene.Frame) {
			rows := a.queueView.draw(frame.View, keyHint{key: firstKey(a.keys.application, manageQueue), label: "manage"})
			shown.Stage(frame, queueFrame{a.lifecycle.state.context, rows})
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			target, _ := event.Read(&shown, func(panel queueFrame) queueTarget {
				target := queueTarget{session: panel.session}
				for _, row := range panel.rows {
					if mouse.Pos.In(row.area) {
						target.entry = row.entry
					}
				}
				return target
			})
			if !a.lifecycle.state.context.current(target.session) {
				return event.Result(true)
			}
			switch {
			case target.entry != "":
				a.queueEditor.editWaiting(target.entry)
			case len(a.queueView.snapshot.Waiting()) > 0:
				a.queueEditor.ShowQueue()
			}
			return event.Result(true)
		},
	})
}

// draw lists what the agent reads next, in that order. A single row names the
// first of it.
func (q *queueView) draw(view grid.View, manage keyHint) []queueRow {
	full, height := view.Size()
	waiting := q.snapshot.Waiting()
	if full < queueMinWidth || height <= 0 {
		return nil
	}
	top := min(q.steeringRows(), height-1)
	width := full
	if len(waiting) > 0 && manage.key != "" {
		hint := manage.line(q.theme)
		hint.Draw(view, width-hint.Width(), top)
		width -= hint.Width() + controlGap
	}
	count := text.Of(fmt.Sprintf("%d queued", len(waiting)), q.theme.Strong)
	if len(q.steering) > 0 {
		room := full
		if top == 0 && len(waiting) > 0 {
			count.Draw(view, width-count.Width(), 0)
			room = width - count.Width() - controlGap
		}
		x := text.Of(q.steeringLabel(), q.theme.Strong).Draw(view, 0, 0) + 2
		messageLine(q.theme, q.steering[len(q.steering)-1], room-x).Draw(view, x, 0)
	}
	if len(waiting) == 0 || top < q.steeringRows() {
		return nil
	}
	x := count.Draw(view, 0, top)
	var rows []queueRow
	place := func(entry authoring.QueueEntry, x, y, width int) {
		rows = append(rows, queueRow{entry.ID, grid.Area(x, y, messageLine(q.theme, entry.Message, width-x).Draw(view, x, y), 1)})
	}
	if height-top == 1 {
		place(waiting[0], x+2, top, width)
		return rows
	}
	for index, entry := range waiting[:min(len(waiting), height-top-1)] {
		place(entry, 2, top+index+1, full)
	}
	return rows
}

func messageLine(theme kit.Theme, message authoring.Message, width int) text.Line {
	return text.Of(statusLineText(messageLabel(message)), theme.Muted).Truncate(max(width, 1), theme.Glyphs.Ellipsis)
}

func messageLabel(message authoring.Message) string {
	label := strings.TrimSpace(message.Text)
	if line, _, ok := strings.Cut(label, "\n"); ok {
		label = strings.TrimSpace(line)
	}
	attachments := len(message.Attachments)
	if label == "" && attachments > 0 {
		label = "@" + message.Attachments[0].Name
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
	r.syncQueue()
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
	if !r.nextPromptDue() || r.runAdmissionBlocked() || r.session.current.Held() ||
		r.tasks.operations.Active(pendingRunRecoveryOperation) {
		return false
	}
	pending, ok := r.queue.BeginDispatch(r.session.current.ID)
	if !ok {
		return false
	}
	r.syncQueue()
	if !r.startQueuedRun(pending) {
		r.queue.ReleasePreparation(r.session.current.ID)
		r.syncQueue()
		return false
	}
	r.execution.advanceQueue()
	return true
}

// nextPlace puts a prompt ahead of a queue that waits for the user.
func (r *runs) nextPlace() workbench.QueuePlace {
	if r.occupied() || r.nextPromptDue() {
		return workbench.BehindWaiting
	}
	return workbench.AheadOfWaiting
}

func (r *runs) nextPromptDue() bool {
	next, waiting := r.queue.Snapshot(r.session.current.ID).Next()
	latest, _ := r.conversation().CurrentRun()
	return waiting && r.execution.queue.due(next, latest)
}

// callForPrompt lets a new prompt go out as soon as the session is free. One
// that is written during a Run waits to see how that ends.
func (r *runs) callForPrompt(id authoring.CommandID) {
	if !r.occupied() && !r.nextPromptDue() {
		r.execution.queue.called = authoring.QueueEntryID(id)
	}
}

// occupied reports a Run that is active or on its way. One that is stopping has
// left its place to the next prompt.
func (r *runs) occupied() bool {
	if r.stopping() {
		return false
	}
	_, starting := r.queue.Dispatching(r.session.current.ID)
	return starting || r.blocksAdmission()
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
	if r.session.current.Held() {
		return conversation.ErrSessionHeld
	}
	return nil
}

// dispatchPromoted calls for the prompt at the head. An active Run makes room for
// it, and a session that is still updating sends it right afterwards.
func (r *runs) dispatchPromoted(id authoring.QueueEntryID) {
	r.execution.queue.called = id
	if r.blocksAdmission() {
		r.cancel()
		return
	}
	r.drainQueue()
}

func (r *runs) syncQueue() { r.queueEditor.sync() }

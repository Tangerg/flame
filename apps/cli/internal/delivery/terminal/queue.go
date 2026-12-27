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

type queueView struct {
	theme   kit.Theme
	prompts workbench.QueueView
	// steering holds what the current Run has not read yet.
	steering []authoring.Message
}

func newQueueView(theme kit.Theme) *queueView {
	return &queueView{theme: theme}
}

func (q *queueView) Set(prompts workbench.QueueView) { q.prompts = prompts }

func (q *queueView) SetSteering(messages []authoring.Message) { q.steering = messages }

func (q *queueView) HeightForWidth(width int) int {
	if width < queueMinWidth {
		return 0
	}
	return q.steeringRows() + q.waitingRows()
}

func (q *queueView) steeringRows() int { return min(len(q.steering), 1) }

func (q *queueView) waitingRows() int {
	waiting := len(q.prompts.Waiting)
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
	if waiting := len(q.prompts.Waiting); waiting > 0 {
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
	prompt authoring.PromptID
	area   image.Rectangle
}

func (a *app) queuePanel() scene.Element {
	type queueFrame struct {
		session *sessionContextLease
		rows    []queueRow
	}
	type queueTarget struct {
		session *sessionContextLease
		prompt  authoring.PromptID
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
						target.prompt = row.prompt
					}
				}
				return target
			})
			if !a.lifecycle.state.context.current(target.session) {
				return event.Result(true)
			}
			switch {
			case target.prompt != "":
				a.queueEditor.editWaiting(target.prompt)
			case len(a.queueView.prompts.Waiting) > 0:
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
	waiting := q.prompts.Waiting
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
	place := func(prompt workbench.WaitingPrompt, x, y, width int) {
		rows = append(rows, queueRow{prompt.ID, grid.Area(x, y, messageLine(q.theme, prompt.Message, width-x).Draw(view, x, y), 1)})
	}
	if height-top == 1 {
		place(waiting[0], x+2, top, width)
		return rows
	}
	for index, prompt := range waiting[:min(len(waiting), height-top-1)] {
		place(prompt, 2, top+index+1, full)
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
func hiddenLines(message authoring.Message) string {
	if more := strings.Count(strings.TrimSpace(message.Text), "\n"); more > 0 {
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
	id := r.session.Info.ID
	if r.queue.Sending(id) && (r.runAdmissionBlocked() || r.execution.opening == nil ||
		r.tasks.operations.Active(pendingRunRecoveryOperation) || !r.closeStart(r.execution.opening.Prompt)) {
		return false
	}
	if !r.nextPromptDue() || r.runAdmissionBlocked() || r.session.Session().Held() ||
		r.tasks.operations.Active(pendingRunRecoveryOperation) {
		return false
	}
	prompt, ok := r.queue.BeginDispatch(id)
	if !ok {
		return false
	}
	r.syncQueue()
	if !r.startQueuedRun(prompt) {
		r.queue.ReleasePreparation(id)
		r.syncQueue()
		return false
	}
	r.advanceQueue()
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
	next, waiting := r.queue.View(r.session.Info.ID).Next()
	latest, _ := r.session.currentRun()
	return waiting && r.execution.queue.due(next, latest)
}

// callForPrompt lets a new prompt go out as soon as the session is free. One
// that is written during a Run waits to see how that ends.
func (r *runs) callForPrompt(id authoring.PromptID) {
	if !r.occupied() && !r.nextPromptDue() {
		r.execution.queue.called = id
	}
}

// occupied reports a Run that is active or on its way. One that is stopping has
// left its place to the next prompt.
func (r *runs) occupied() bool {
	if r.stopping() {
		return false
	}
	// A Run can finish before the Start reply releases its queue entry.
	return r.session.busy() || r.queue.Sending(r.session.Info.ID) && !r.openingVisible(r.session.View)
}

// closeStart ends a prompt whose Run exists. It tries again as long as the
// local store cannot be written.
func (r *runs) closeStart(prompt authoring.PromptID) bool {
	err := r.settleStart(prompt)
	if err != nil && !errors.Is(err, workbench.ErrAwaitingCancellation) {
		r.report(workbenchRunOutbox, err)
		r.retryAuthoringSettlement(
			pendingRunSettlementOperation,
			func() error { return r.settleStart(prompt) },
			r.finishAuthoringSettlementRecovery,
		)
	}
	return err == nil
}

func (r *runs) settleStart(prompt authoring.PromptID) error {
	settled, err := r.queue.Settle(r.session.Info.ID, prompt)
	if err == nil {
		r.releaseObservedOpening()
	}
	return r.presentRetired(settled, err)
}

func (r *runs) retirePrompt(prompt authoring.PromptID) error {
	return r.presentRetired(r.queue.Retire(r.session.Info.ID, prompt))
}

func (r *runs) presentRetired(retired bool, err error) error {
	if retired {
		r.report(workbenchRunOutbox, nil)
		r.syncQueue()
	}
	return err
}

func (r *runs) retryCanceledRuntimeOwnership(runID string, opening authoring.PromptID) {
	r.retryAuthoringSettlement(
		ownershipSettlementOperation,
		func() error { return r.retireCanceledRuntimeOwnership(runID, opening) },
		func() { r.finishCanceledRuntimeOwnershipRecovery(runID, opening) },
	)
}

func (r *runs) retryAuthoringSettlement(slot operationSlot, settle func() error, finish func()) {
	if r.tasks.operations.Active(slot) {
		return
	}
	sessionID := r.session.Info.ID
	r.tasks.operations.GoSessionSettlement(slot, func(ctx context.Context, lease *operationLease) {
		for failures := 1; ; failures++ {
			if err := runtimeRecoveryBackoff.Wait(ctx, failures); err != nil {
				return
			}
			completed := false
			if err := r.tasks.deliver(ctx, func() {
				if !r.tasks.operations.Current(lease) || r.link.terminalClosed() || r.session.Info.ID != sessionID {
					return
				}
				if settle() != nil || !r.tasks.operations.Release(lease) {
					return
				}
				completed = true
				finish()
			}); err != nil || completed {
				return
			}
		}
	})
}

// A canceled ownership retry may outlive the queue drain that starts the next
// run. It must only clear the opening identity it originally owned; otherwise
// a late local disk recovery could detach the successor's lifecycle.
func (r *runs) finishCanceledRuntimeOwnershipRecovery(runID string, opening authoring.PromptID) {
	if current := r.execution.opening; current != nil && *current == (openingReceipt{RunID: runID, Prompt: opening}) {
		r.execution.opening = nil
	}
	r.report(workbenchCancellationOwnership, nil)
	r.finishAuthoringSettlementRecovery()
}

func (r *runs) finishAuthoringSettlementRecovery() {
	if r.runAdmissionBlocked() || r.drainQueue() {
		return
	}
	if r.session.outcome().Kind != "" {
		r.settleCurrentRunStatus()
		r.syncAnimation()
	}
}

func (r *runs) queueSendBlocked() error {
	if r.tasks.operations.Active(sessionChangeOperation) {
		return sessionChangeOperation.busy()
	}
	if r.session.missing {
		return errSessionRequiredForPrompt
	}
	if r.session.Session().Held() {
		return conversation.ErrSessionHeld
	}
	return nil
}

// dispatchPromoted calls for the prompt at the head. An active Run makes room for
// it, and a session that is still updating sends it right afterwards.
func (r *runs) dispatchPromoted(id authoring.PromptID) {
	r.execution.queue.called = id
	if r.blocksAdmission() {
		r.cancel()
		return
	}
	r.drainQueue()
}

func (r *runs) syncQueue() { r.queueEditor.sync() }

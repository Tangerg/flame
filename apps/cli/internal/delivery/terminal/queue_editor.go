package terminal

import (
	"errors"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/program"
)

type queueRun interface {
	drainQueue() bool
	queueSendBlocked() error
	dispatchPromoted(authoring.PromptID)
}

type queueEditor struct {
	queue   *workbench.Queue
	session *sessionState
	run     queueRun
	notices control.Notices
	view    *queueView
	drawer  *queueDrawer
	dialog  *base.Dialog
}

type queueEditorConfig struct {
	queue   *workbench.Queue
	session *sessionState
	run     queueRun
	notices control.Notices
	view    *queueView
	stack   *control.Stack
	keys    queueKeys
	clip    program.Clipboard
	// columns are those of the composer.
	columns func(image.Point) int
}

func newQueueEditor(cfg queueEditorConfig) *queueEditor {
	q := &queueEditor{queue: cfg.queue, session: cfg.session, run: cfg.run, notices: cfg.notices, view: cfg.view}
	q.drawer = newQueueDrawer(cfg.stack, cfg.keys, cfg.clip, cfg.notices, queueDrawerActions{
		BeginEdit:  q.holdPrompt,
		SaveEdit:   q.savePrompt,
		CancelEdit: q.releasePrompt,
		Remove:     q.removePrompt,
		Move:       q.movePrompt,
		SendNow:    q.sendQueuedNow,
		Dismiss:    func() { q.dialog.Dismiss() },
		Front:      func() bool { return q.dialog.Foreground() },
	})
	q.dialog = cfg.stack.Page(base.DialogConfig{
		Title: "Queue", Content: q.drawer.Element(),
		Place: func(space image.Point) image.Rectangle { return q.drawer.place(space, cfg.columns(space)) },
		CloseRequest: func() {
			if q.drawer.Editing() {
				q.drawer.cancelEdit()
				return
			}
			q.dialog.Dismiss()
		},
		Dismissed: func() {
			if err := q.drawer.releaseEdit(); err != nil && !errors.Is(err, workbench.ErrPromptNotFound) {
				q.notices.Warn(err.Error())
			}
		},
	})
	return q
}

// rows is the height of the open drawer.
func (q *queueEditor) rows() int {
	if !q.dialog.Open() {
		return 0
	}
	return q.drawer.rows()
}

func (q *queueEditor) sync() []workbench.WaitingPrompt {
	prompts := q.queue.View(q.session.Info.ID)
	q.view.Set(prompts)
	q.drawer.Set(prompts.Waiting)
	q.dialog.SetTitle("Queue · " + countedNoun(len(prompts.Waiting), promptNoun))
	if len(prompts.Waiting) == 0 && q.dialog.Open() {
		q.dialog.Dismiss()
	}
	return prompts.Waiting
}

func (q *queueEditor) ShowQueue() {
	if len(q.sync()) == 0 {
		q.notices.Tell("the queue is empty")
		return
	}
	q.dialog.Show()
}

func (q *queueEditor) openLatest() bool {
	if len(q.view.prompts.Waiting) == 0 {
		return false
	}
	q.ShowQueue()
	q.drawer.list.Do(base.SelectLast)
	return true
}

func (q *queueEditor) editWaiting(id authoring.PromptID) {
	// A run can finish and advance the queue between paint and mouse delivery.
	for index, prompt := range q.sync() {
		if prompt.ID == id {
			q.drawer.list.Select(index)
			q.dialog.Show()
			q.drawer.beginEdit(prompt.Prompt)
			return
		}
	}
	q.notices.Tell("that prompt is no longer waiting")
}

func (q *queueEditor) holdPrompt(id authoring.PromptID) (heldPrompt, error) {
	held := heldPrompt{sessionID: q.session.Info.ID, id: id}
	if err := q.queue.Hold(held.sessionID, id); err != nil {
		return heldPrompt{}, err
	}
	q.sync()
	return held, nil
}

func (q *queueEditor) savePrompt(held heldPrompt, message authoring.Message, disposition queuedEditDisposition) error {
	if err := q.queue.Update(held.sessionID, held.id, message); err != nil {
		return err
	}
	q.sync()
	if disposition == promoteNow {
		return q.sendQueuedNow(held.id)
	}
	q.run.drainQueue()
	return nil
}

func (q *queueEditor) releasePrompt(held heldPrompt) error {
	if err := q.queue.Release(held.sessionID, held.id); err != nil {
		return err
	}
	if held.sessionID == q.session.Info.ID {
		q.sync()
		q.run.drainQueue()
	}
	return nil
}

func (q *queueEditor) removePrompt(id authoring.PromptID) error {
	if _, err := q.queue.Remove(q.session.Info.ID, id); err != nil {
		return err
	}
	q.sync()
	return nil
}

func (q *queueEditor) movePrompt(id authoring.PromptID, offset int) error {
	if err := q.queue.Move(q.session.Info.ID, id, offset); err != nil {
		return err
	}
	q.sync()
	return nil
}

func (q *queueEditor) sendQueuedNow(id authoring.PromptID) error {
	if err := q.run.queueSendBlocked(); err != nil {
		return err
	}
	if err := q.queue.Promote(q.session.Info.ID, id); err != nil {
		return err
	}
	q.sync()
	q.run.dispatchPromoted(id)
	return nil
}

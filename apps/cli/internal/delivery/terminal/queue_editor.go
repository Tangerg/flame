package terminal

import (
	"errors"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
)

type queueRun interface {
	drainQueue() bool
	queueSendBlocked() error
	dispatchPromoted() error
	message(label string)
}

type queueEditor struct {
	queue   *workbench.Queue
	session *sessionState
	run     queueRun
	view    *queueView
	drawer  *queueDrawer
	dialog  *base.Dialog
}

type queueEditorConfig struct {
	queue   *workbench.Queue
	session *sessionState
	run     queueRun
	view    *queueView
	stack   *workspaceScene
	theme   kit.Theme
	keys    queueKeys
	clip    program.Clipboard
	// columns are those of the composer.
	columns func(image.Point) int
}

func newQueueEditor(cfg queueEditorConfig) *queueEditor {
	q := &queueEditor{queue: cfg.queue, session: cfg.session, run: cfg.run, view: cfg.view}
	q.drawer = newQueueDrawer(cfg.theme, cfg.keys, cfg.clip, queueDrawerActions{
		BeginEdit:  q.holdQueuedPrompt,
		SaveEdit:   q.saveQueuedPrompt,
		CancelEdit: q.releaseQueuedPrompt,
		Remove:     q.removeQueuedPrompt,
		Move:       q.moveQueuedPrompt,
		SendNow:    q.sendQueuedNow,
		Dismiss:    func() { q.dialog.Dismiss() },
	})
	q.dialog = base.NewDialog(base.DialogConfig{
		Layers: cfg.stack.Layers, Title: "Queue",
		Content: cfg.stack.layer(q.drawer.Element()),
		Place:   func(space image.Point) image.Rectangle { return q.drawer.place(space, cfg.columns(space)) },
		CloseRequest: func() {
			if q.drawer.Editing() {
				q.drawer.cancelEdit()
				return
			}
			q.dialog.Dismiss()
		},
		Dismissed: func() {
			if err := q.drawer.releaseEdit(); err != nil && !errors.Is(err, authoring.ErrEntryNotFound) {
				q.run.message(err.Error())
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

func (q *queueEditor) sync() authoring.QueueSnapshot {
	snapshot := q.queue.Snapshot(q.session.current.ID)
	q.view.Set(snapshot)
	q.drawer.Set(snapshot)
	count := len(snapshot.Waiting())
	label := countedNoun(count, promptNoun)
	q.dialog.SetTitle("Queue · " + label)
	q.dialog.SetDescription("Manage " + label + " waiting behind the current turn")
	if count == 0 && q.dialog.Open() {
		q.dialog.Dismiss()
	}
	return snapshot
}

func (q *queueEditor) ShowQueue() {
	snapshot := q.sync()
	if len(snapshot.Waiting()) == 0 {
		q.run.message("queue is empty")
		return
	}
	q.drawer.ResetNotice()
	q.dialog.Show()
}

func (q *queueEditor) openLatest() bool {
	if len(q.view.snapshot.Waiting()) == 0 {
		return false
	}
	q.ShowQueue()
	q.drawer.list.Do(base.SelectLast)
	return true
}

func (q *queueEditor) editWaiting(id authoring.QueueEntryID) {
	// A run can finish and advance the queue between paint and mouse delivery.
	for index, entry := range q.sync().Waiting() {
		if entry.ID == id {
			q.drawer.ResetNotice()
			q.drawer.list.Select(index)
			q.dialog.Show()
			q.drawer.beginEdit(entry)
			return
		}
	}
	q.run.message("that prompt is no longer waiting")
}

func (q *queueEditor) holdQueuedPrompt(entry authoring.QueueEntry) error {
	if entry.SessionID != q.session.current.ID {
		return errors.New("queued prompt belongs to another session")
	}
	if dispatching, ok := q.queue.Dispatching(entry.SessionID); ok && dispatching.ID == entry.ID {
		return errQueuedPromptDispatching
	}
	if err := q.queue.Hold(entry.SessionID, entry.ID); err != nil {
		return err
	}
	q.sync()
	return nil
}

func (q *queueEditor) saveQueuedPrompt(entry authoring.QueueEntry, message authoring.Message, disposition queuedEditDisposition) error {
	if entry.SessionID != q.session.current.ID {
		return errors.New("queued prompt belongs to another session")
	}
	if dispatching, ok := q.queue.Dispatching(entry.SessionID); ok && dispatching.ID == entry.ID {
		return errQueuedPromptDispatching
	}
	if err := q.queue.Update(entry.SessionID, entry.ID, message); err != nil {
		return err
	}
	q.sync()
	if disposition == promoteNow {
		return q.sendQueuedNow(entry.ID)
	}
	q.run.drainQueue()
	return nil
}

func (q *queueEditor) releaseQueuedPrompt(entry authoring.QueueEntry) error {
	if err := q.queue.Release(entry.SessionID, entry.ID); err != nil {
		return err
	}
	if entry.SessionID != q.session.current.ID {
		return nil
	}
	q.sync()
	q.run.drainQueue()
	return nil
}

func (q *queueEditor) removeQueuedPrompt(id authoring.QueueEntryID) error {
	if entry, ok := q.queue.Dispatching(q.session.current.ID); ok && id == entry.ID {
		return errQueuedPromptDispatching
	}
	if _, err := q.queue.Remove(q.session.current.ID, id); err != nil {
		return err
	}
	snapshot := q.sync()
	if len(snapshot.Waiting()) == 0 {
		q.run.message("queue is empty")
	}
	return nil
}

func (q *queueEditor) moveQueuedPrompt(id authoring.QueueEntryID, offset int) error {
	if entry, ok := q.queue.Dispatching(q.session.current.ID); ok && id == entry.ID {
		return errQueuedPromptDispatching
	}
	if err := q.queue.Move(q.session.current.ID, id, offset); err != nil {
		return err
	}
	q.sync()
	return nil
}

func (q *queueEditor) sendQueuedNow(id authoring.QueueEntryID) error {
	if entry, ok := q.queue.Dispatching(q.session.current.ID); ok && id == entry.ID {
		return errQueuedPromptDispatching
	}
	if err := q.run.queueSendBlocked(); err != nil {
		return err
	}
	if err := q.queue.Promote(q.session.current.ID, id); err != nil {
		return err
	}
	q.sync()
	return q.run.dispatchPromoted()
}

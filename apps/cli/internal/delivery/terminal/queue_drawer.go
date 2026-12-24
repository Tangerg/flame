package terminal

import (
	"context"
	"errors"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const queueEditorMaxRows = 4

const queueDrawerVisibleRows = 3

const (
	queueSend    keymap.Action = "queue-send"
	queueEdit    keymap.Action = "queue-edit"
	queueRemove  keymap.Action = "queue-remove"
	queueEarlier keymap.Action = "queue-earlier"
	queueLater   keymap.Action = "queue-later"
)

type queueDrawerActions struct {
	BeginEdit  func(authoring.QueueEntry) error
	SaveEdit   func(authoring.QueueEntry, authoring.Message, queuedEditDisposition) error
	CancelEdit func(authoring.QueueEntry) error
	Remove     func(authoring.QueueEntryID) error
	Move       func(authoring.QueueEntryID, int) error
	SendNow    func(authoring.QueueEntryID) error
	Dismiss    func()
}

type queueDrawer struct {
	theme   kit.Theme
	keys    queueKeys
	actions queueDrawerActions

	list         *base.List[authoring.QueueEntry]
	editingEntry *authoring.QueueEntry
	clipboard    base.Clipboard
	editor       *kit.Editor
	notice       string
	group        *scene.Group
	frame, hints image.Rectangle
}

func newQueueDrawer(theme kit.Theme, keys queueKeys, clipboard base.Clipboard, actions queueDrawerActions) *queueDrawer {
	drawer := &queueDrawer{theme: theme, keys: keys, clipboard: clipboard, actions: actions}
	drawer.list = base.NewList(base.ListConfig[authoring.QueueEntry]{RowsConfig: base.RowsConfig[authoring.QueueEntry]{
		Key: func(entry authoring.QueueEntry) string { return string(entry.ID) },
		Row: drawer.drawEntry, Look: theme.Look(), FollowSelection: true,
		Act: func(_ context.Context, entry authoring.QueueEntry, action keymap.Action) (scene.ActionState, error) {
			// A click on the row itself only selects it.
			if action == base.Activate {
				return scene.Unchanged, scene.ErrUnavailable
			}
			drawer.perform(entry, action)
			return scene.Applied, nil
		},
	}})
	hints := newKeyHintRow(theme, drawer.keyHints, func() keyHint { return keyHint{label: drawer.notice} }, func(action keymap.Action) {
		drawer.handleAction(action)
	})
	drawer.group = scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{Paint: drawer.draw},
		Items:   []scene.Item{{Element: drawer.list.Element()}, {Element: hints}},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle {
			return []image.Rectangle{drawer.box().InnerRect(drawer.frame.Size()).Add(drawer.frame.Min), drawer.hints}
		},
	})
	return drawer
}

func (q *queueDrawer) Element() scene.Element { return q.group.Element() }

func (q *queueDrawer) showBody(body scene.Element) {
	items := q.group.Items()
	items[0].Element = body
	if err := q.group.Set(items...); err != nil {
		panic(err)
	}
	if body.Alive() {
		if err := body.RequestFocusFirst(); err != nil && !errors.Is(err, scene.ErrUnavailable) {
			panic(err)
		}
	}
}

func (q *queueDrawer) Set(snapshot authoring.QueueSnapshot) {
	entries := snapshot.Waiting()
	q.list.SetItems(entries)
	if !q.Editing() {
		return
	}
	for _, entry := range entries {
		if entry.ID == q.editingEntry.ID && entry.SessionID == q.editingEntry.SessionID {
			// A committed update releases the hold even if dispatch later fails.
			if !entry.Held {
				q.endEdit()
			}
			return
		}
	}
	if err := q.releaseEdit(); err != nil && !errors.Is(err, authoring.ErrEntryNotFound) {
		q.notice = err.Error()
	}
}

func (q *queueDrawer) ResetNotice() { q.notice = "" }

func (q *queueDrawer) Editing() bool { return q.editingEntry != nil }

func (q *queueDrawer) handleAction(action keymap.Action) bool {
	if q.Editing() {
		switch action {
		case queueSend:
			q.saveEdit(promoteNow)
		case sendPrompt:
			q.saveEdit(stayQueued)
		case insertNewline:
			return q.editor.Controller().Do(action)
		case base.Cancel:
			q.cancelEdit()
		default:
			return false
		}
		return true
	}
	switch action {
	case base.Close:
		q.actions.Dismiss()
	case base.SelectNext, base.SelectPrev:
		return q.list.Do(action)
	case queueLater:
		q.moveSelected(1)
	case queueEarlier:
		q.moveSelected(-1)
	case queueEdit, queueSend, queueRemove:
		if entry, ok := q.list.PresentedCurrent(); ok {
			q.perform(entry, action)
		}
	default:
		return false
	}
	return true
}

func (q *queueDrawer) perform(entry authoring.QueueEntry, action keymap.Action) {
	switch action {
	case queueEdit:
		q.beginEdit(entry)
	case queueSend:
		if err := q.actions.SendNow(entry.ID); err != nil {
			q.notice = err.Error()
			return
		}
		q.notice = promoteNow.notice()
	case queueRemove:
		if err := q.actions.Remove(entry.ID); err != nil {
			q.notice = err.Error()
			return
		}
		q.notice = "queued prompt removed"
	}
}

func (q *queueDrawer) beginEdit(entry authoring.QueueEntry) {
	if err := q.actions.BeginEdit(entry); err != nil {
		q.notice = err.Error()
		return
	}
	q.editingEntry = new(entry)
	q.editor = kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			Session: newDraftSession(func(message string) { q.notice = message }), MaxRows: queueEditorMaxRows,
			Keys: q.keys.text, Clipboard: q.clipboard, Placeholder: "Edit queued prompt",
		},
		Scope: q.theme.Scope(), Prompt: kit.Glyphs.Prompt,
	})
	installMessage(q.editor.Controller(), entry.Message)
	q.showBody(q.editor.Element())
	q.notice = ""
}

func (q *queueDrawer) cancelEdit() {
	if err := q.releaseEdit(); err != nil {
		q.notice = err.Error()
		return
	}
	q.notice = "edit discarded"
}

func (q *queueDrawer) releaseEdit() error {
	if !q.Editing() {
		return nil
	}
	entry := *q.editingEntry
	q.endEdit()
	return q.actions.CancelEdit(entry)
}

func (q *queueDrawer) endEdit() {
	q.editingEntry = nil
	q.editor = nil
	q.showBody(q.list.Element())
}

type queuedEditDisposition uint8

const (
	stayQueued queuedEditDisposition = iota
	promoteNow
)

func (d queuedEditDisposition) notice() string {
	if d == promoteNow {
		return "queued prompt promoted for immediate send"
	}
	return "queued prompt updated"
}

func (q *queueDrawer) saveEdit(disposition queuedEditDisposition) {
	if !q.Editing() {
		return
	}
	entry := *q.editingEntry
	message, err := contentMessage(q.editor.Controller().Snapshot().Content)
	if err != nil {
		q.notice = err.Error()
		return
	}
	if err := q.actions.SaveEdit(entry, message, disposition); err != nil {
		q.notice = err.Error()
		return
	}
	q.notice = disposition.notice()
}

func (q *queueDrawer) moveSelected(offset int) {
	entry, ok := q.list.PresentedCurrent()
	if !ok {
		return
	}
	if err := q.actions.Move(entry.ID, offset); err != nil {
		if !errors.Is(err, authoring.ErrMoveUnavailable) {
			q.notice = err.Error()
		}
		return
	}
	q.notice = "queued prompt reordered"
}

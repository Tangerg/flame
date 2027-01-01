package terminal

import (
	"context"
	"errors"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const queueEditorMaxRows = 4

const queueDrawerVisibleRows = 3

const (
	sendPromptAction = "send the prompt"
	leaveQueuedEdit  = "put the prompt back into the queue"
)

const (
	queueSend    keymap.Action = "queue-send"
	queueEdit    keymap.Action = "queue-edit"
	queueRemove  keymap.Action = "queue-remove"
	queueEarlier keymap.Action = "queue-earlier"
	queueLater   keymap.Action = "queue-later"
)

// heldPrompt stays in the queue it was taken from, also when the user opens
// another session.
type heldPrompt struct {
	sessionID string
	id        authoring.PromptID
}

type queueDrawerActions struct {
	BeginEdit  func(authoring.PromptID) (heldPrompt, error)
	SaveEdit   func(heldPrompt, authoring.Message, queuedEditDisposition) error
	CancelEdit func(heldPrompt) error
	Remove     func(authoring.PromptID) error
	Move       func(authoring.PromptID, int) error
	SendNow    func(authoring.PromptID) error
	Dismiss    func()
	// Front reports whether nothing covers the drawer.
	Front func() bool
}

type queueDrawer struct {
	theme   kit.Theme
	keys    queueKeys
	actions queueDrawerActions

	list         *base.List[workbench.WaitingPrompt]
	editing      *heldPrompt
	clipboard    base.Clipboard
	editor       *kit.Editor
	notices      control.Notices
	group        *scene.Group
	frame, hints image.Rectangle
}

func newQueueDrawer(stack *control.Stack, keys queueKeys, clipboard base.Clipboard, to control.Notices, actions queueDrawerActions) *queueDrawer {
	theme := stack.Theme
	drawer := &queueDrawer{theme: theme, keys: keys, clipboard: clipboard, notices: to, actions: actions}
	drawer.list = base.NewList(base.ListConfig[workbench.WaitingPrompt]{RowsConfig: base.RowsConfig[workbench.WaitingPrompt]{
		Key: func(prompt workbench.WaitingPrompt) string { return string(prompt.ID) },
		Row: drawer.drawPrompt, Look: theme.Look(), FollowSelection: true,
		Act: func(_ context.Context, prompt workbench.WaitingPrompt, action keymap.Action) (scene.ActionState, error) {
			// A click on the row itself only selects it.
			if action == base.Activate {
				return scene.Unchanged, scene.ErrUnavailable
			}
			drawer.perform(prompt.Prompt, action)
			return scene.Applied, nil
		},
	}})
	hints := stack.HintRow(actions.Front, func(int) ([]control.Hint, control.Hint) { return drawer.keyHints(), control.Hint{} }, func(action keymap.Action) {
		drawer.handleAction(action)
	})
	drawer.group = scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{Paint: drawer.draw},
		Items:   []scene.Item{{Element: drawer.list.Element()}, {Element: scene.NewElement(hints)}},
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

func (q *queueDrawer) Set(waiting []workbench.WaitingPrompt) {
	q.list.SetItems(waiting)
	if !q.Editing() {
		return
	}
	for _, prompt := range waiting {
		if prompt.ID == q.editing.id {
			// A committed update releases the hold even if dispatch later fails.
			if !prompt.Held {
				q.endEdit()
			}
			return
		}
	}
	if err := q.releaseEdit(); err != nil && !errors.Is(err, workbench.ErrPromptNotFound) {
		warnFailed(q.notices, leaveQueuedEdit, err)
	}
}

func (q *queueDrawer) Editing() bool { return q.editing != nil }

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
		if prompt, ok := q.list.PresentedCurrent(); ok {
			q.perform(prompt.Prompt, action)
		}
	default:
		return false
	}
	return true
}

func (q *queueDrawer) perform(prompt authoring.Prompt, action keymap.Action) {
	switch action {
	case queueEdit:
		q.beginEdit(prompt)
	case queueSend:
		if err := q.actions.SendNow(prompt.ID); err != nil {
			warnFailed(q.notices, sendPromptAction, err)
		}
	case queueRemove:
		if err := q.actions.Remove(prompt.ID); err != nil {
			warnFailed(q.notices, "remove the prompt", err)
		}
	}
}

func (q *queueDrawer) beginEdit(prompt authoring.Prompt) {
	held, err := q.actions.BeginEdit(prompt.ID)
	if err != nil {
		warnFailed(q.notices, "edit the prompt", err)
		return
	}
	q.editing = &held
	q.editor = kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			Session: newDraftSession(q.notices), MaxRows: queueEditorMaxRows,
			Keys: q.keys.text, Clipboard: q.clipboard, Placeholder: "Edit queued prompt",
		},
		Scope: q.theme.Scope(), Prompt: kit.Glyphs.Prompt,
	})
	installMessage(q.editor.Controller(), prompt.Message)
	q.showBody(q.editor.Element())
}

func (q *queueDrawer) cancelEdit() {
	if err := q.releaseEdit(); err != nil {
		warnFailed(q.notices, leaveQueuedEdit, err)
	}
}

func (q *queueDrawer) releaseEdit() error {
	if !q.Editing() {
		return nil
	}
	held := *q.editing
	q.endEdit()
	return q.actions.CancelEdit(held)
}

func (q *queueDrawer) endEdit() {
	q.editing = nil
	q.editor = nil
	q.showBody(q.list.Element())
}

type queuedEditDisposition uint8

const (
	stayQueued queuedEditDisposition = iota
	promoteNow
)

func (q *queueDrawer) saveEdit(disposition queuedEditDisposition) {
	if !q.Editing() {
		return
	}
	message, err := contentMessage(q.editor.Controller().Snapshot().Content)
	if err == nil {
		err = q.actions.SaveEdit(*q.editing, message, disposition)
	}
	if err != nil {
		warnFailed(q.notices, "save the prompt", err)
	}
}

func (q *queueDrawer) moveSelected(offset int) {
	prompt, ok := q.list.PresentedCurrent()
	if !ok {
		return
	}
	if err := q.actions.Move(prompt.ID, offset); err != nil && !errors.Is(err, workbench.ErrMoveUnavailable) {
		warnFailed(q.notices, "move the prompt", err)
	}
}

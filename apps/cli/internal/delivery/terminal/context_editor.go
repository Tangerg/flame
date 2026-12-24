package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const saveContextDocument keymap.Action = "save document"

type contextEditor struct {
	scene.Element
	composer *kit.Editor
	theme    kit.Theme
	keys     keymap.Map
	save     func(string)
	phase    contextSavePhase
	failure  string
}

type contextSavePhase uint8

const (
	contextUnsaved contextSavePhase = iota
	contextSaving
	contextSaveFailed
	contextSavedWithNewEdits
)

func (c *contextEditor) notice() string {
	switch c.phase {
	case contextSaving:
		return "Saving…"
	case contextSaveFailed:
		return c.failure
	case contextSavedWithNewEdits:
		return "Saved. New edits remain unsaved."
	default:
		return ""
	}
}

type contextEditorRequest struct {
	Title       string
	Description string
	Content     string
	Placeholder string
	Save        func(string, func(error) bool) error
	Dismissed   func()
}

type contextEditorSession struct {
	dialog    *base.Dialog
	dismissed func()
	closed    bool
}

func (c *contextEditorSession) Dismiss() {
	if c == nil || c.closed {
		return
	}
	c.closed = true
	if c.dialog != nil {
		c.dialog.Dismiss()
	}
	if c.dismissed != nil {
		c.dismissed()
	}
}

func newContextEditor(theme kit.Theme, clipboard base.Clipboard, content, placeholder string) *contextEditor {
	keys := base.DefaultEditorKeys()
	keys.Bind(base.InsertNewline, input.Chord{Code: input.Enter})
	c := &contextEditor{
		theme: theme,
		composer: kit.NewEditor(kit.EditorConfig{
			Behavior: base.EditorConfig{
				Initial: content, Placeholder: placeholder, MaxRows: 1_000,
				Keys: keys, Clipboard: clipboard,
			},
			Scope: theme.Scope(),
		}),
	}
	c.keys.Bind(saveContextDocument, input.Ctrl.Rune('s'))
	c.keys.SetPressOnly(saveContextDocument, true)
	group := scene.NewGroup(scene.GroupConfig{
		Items:   []scene.Item{{Element: c.composer.Element()}},
		Element: scene.ElementConfig{Paint: c.paintStatus},
		Layout:  layoutContextEditor,
	})
	c.Element = base.NewShortcuts(base.ShortcutsConfig{
		Content: group.Element(), Keys: &c.keys, First: true,
		Do: func(keymap.Action) bool {
			c.save(c.composer.Controller().Text())
			return true
		},
	}).Element()
	return c
}

const contextStatusRows = 1

func (c *contextEditor) paintStatus(frame scene.Frame) {
	width, height := frame.Size()
	if height <= contextStatusRows {
		return
	}
	notice := c.notice()
	if notice == "" {
		notice = formatKeyBindings(&c.keys, saveContextDocument, "/") + " save · esc close"
	}
	style := c.theme.Subtle
	if c.phase == contextSaveFailed {
		style = c.theme.Danger
	}
	frame.Sub(grid.Area(0, height-contextStatusRows, width, contextStatusRows)).Text(0, 0, notice, style)
}

func layoutContextEditor(space scene.Space, _ []scene.Item) []image.Rectangle {
	height := space.Y
	if height > contextStatusRows {
		height -= contextStatusRows
	}
	return []image.Rectangle{grid.Area(0, 0, space.X, height)}
}

type contextEditing struct {
	stack     *workspaceScene
	theme     kit.Theme
	clipboard base.Clipboard
	notify    func(string)
	active    *contextEditorSession
}

func (e *contextEditing) open(request contextEditorRequest) *contextEditorSession {
	if e.active != nil {
		e.active.Dismiss()
	}
	editor := newContextEditor(e.theme, e.clipboard, request.Content, request.Placeholder)
	var dialog *base.Dialog
	session := &contextEditorSession{}
	session.dismissed = func() {
		if e.active == session {
			e.active = nil
		}
		request.Dismissed()
	}
	editor.save = func(value string) {
		if editor.phase == contextSaving || session.closed || e.active != session {
			return
		}
		enter := func(phase contextSavePhase, failure string) {
			editor.phase, editor.failure = phase, failure
			if dialog != nil {
				dialog.SetDescription(editor.notice())
			}
		}
		enter(contextSaving, "")
		complete := func(err error) bool {
			if session.closed || e.active != session {
				return false
			}
			if err != nil {
				enter(contextSaveFailed, err.Error())
				return false
			}
			if editor.composer.Controller().Text() != value {
				enter(contextSavedWithNewEdits, "")
				return false
			}
			session.Dismiss()
			return true
		}
		if err := request.Save(value, complete); err != nil {
			complete(err)
			e.notify(request.Title + ": " + err.Error())
		}
	}
	dialog = e.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:        request.Title,
			Description:  request.Description,
			Content:      editor.Element,
			CloseRequest: session.Dismiss,
		},
		Scope: e.theme.Scope(),
		Where: layout.Placement{Width: wideDialogWidth, Height: tallDialogHeight},
	})
	session.dialog = dialog
	e.active = session
	dialog.Show()
	return session
}

func (e *contextEditing) dismiss() {
	if e.active != nil {
		e.active.Dismiss()
	}
}

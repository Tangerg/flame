package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const cancelLabel = "Cancel"

const (
	confirmDialogHeight       = 9
	confirmDetailDialogHeight = 26
)

type confirmPrompt struct {
	stack    *workspaceScene
	theme    kit.Theme
	glyphs   kit.Glyphs
	wheel    input.Wheel
	session  *sessionState
	dialog   *presentationDialog
	admitted func() bool
}

func (c *confirmPrompt) ask(title, question, action, content string, confirm func()) {
	c.askWhile(title, question, action, content, nil, confirm)
}

func (c *confirmPrompt) askWhile(title, question, action, content string, admitted func() bool, confirm func()) {
	c.dismiss()
	generation := c.session.context
	choice := base.NewSelect(base.SelectConfig[bool]{
		Same: base.Equal[bool], Label: question, Rows: 2,
		Options: []base.Option[bool]{{Label: cancelLabel, Value: false}, {Label: action, Value: true}},
	})
	var dialog *presentationDialog
	dismiss := func() {
		if c.dialog == dialog {
			c.dismiss()
		}
	}
	formBody := kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []base.Field{choice},
			Keys:   base.DefaultFormKeys(),
			Submit: func(base.SubmissionID) (scene.ActionState, error) {
				if c.dialog != dialog {
					return scene.Unchanged, scene.ErrStale
				}
				selected, ok := choice.Chosen()
				if !ok {
					return scene.Unchanged, base.ErrInvalidValue
				}
				dismiss()
				if selected.Value && c.session.context.current(generation) && (admitted == nil || admitted()) {
					confirm()
				}
				return scene.Applied, nil
			},
		},
		Scope:  c.theme.Scope(),
		Glyphs: c.glyphs,
		Hints:  []keymap.Action{base.Submit, base.Cancel},
	})
	body := formBody.Element()
	placement := layout.Placement{Width: standardDialogWidth, Height: confirmDialogHeight}
	if content != "" {
		viewport := base.NewViewport(base.ViewportConfig{Content: scene.NewElement(scene.Passive(kit.NewParagraph(content, c.theme.Text)))})
		viewport.Scroll().SetWheel(c.wheel)
		pane := &confirmationContentPane{viewport: viewport, form: formBody}
		body = pane.Element()
		placement = layout.Placement{Width: wideDialogWidth, Height: confirmDetailDialogHeight}
	}
	dialog = newPresentationDialog(c.stack, kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   title,
			Content: formNavigation(body, dismiss),
		},
		Scope:  c.theme.Scope(),
		Glyphs: c.glyphs,
		Where:  placement,
	})
	c.dialog, c.admitted = dialog, admitted
	dialog.Show()
}

func (c *confirmPrompt) withdrawUnavailable() {
	if c.admitted != nil && !c.admitted() {
		c.dismiss()
	}
}

func (c *confirmPrompt) dismiss() {
	if c.dialog != nil {
		c.dialog.Dismiss()
		c.dialog, c.admitted = nil, nil
	}
}

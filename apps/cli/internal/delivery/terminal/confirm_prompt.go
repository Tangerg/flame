package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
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
	session  *sessionState
	dialog   *base.Dialog
	admitted func() bool
}

func (c *confirmPrompt) ask(title, question, action, content string, confirm func()) {
	c.askWhile(title, question, action, content, nil, confirm)
}

func (c *confirmPrompt) askWhile(title, question, action, content string, admitted func() bool, confirm func()) {
	c.chooseWhile(title, question, content, admitted, []confirmAction{{action, confirm}})
}

type confirmAction struct {
	label string
	apply func()
}

func (c *confirmPrompt) chooseWhile(title, question, content string, admitted func() bool, actions []confirmAction) {
	c.dismiss()
	generation := c.session.context
	options := []base.Option[int]{{Label: cancelLabel}}
	for i, action := range actions {
		options = append(options, base.Option[int]{Label: action.label, Value: i + 1})
	}
	choice := base.NewSelect(base.SelectConfig[int]{Same: base.Equal[int], Label: question, Rows: len(options), Options: options})
	var dialog *base.Dialog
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
				if selected.Value != 0 && c.session.context.current(generation) && (admitted == nil || admitted()) {
					actions[selected.Value-1].apply()
				}
				return scene.Applied, nil
			},
		},
		Scope:  c.theme.Scope(),
		Glyphs: c.glyphs,
		Hints:  []keymap.Action{base.Submit, base.Cancel},
	})
	body := formBody.Element()
	placement := layout.Placement{Width: standardDialogWidth, Height: confirmDialogHeight + len(actions) - 1}
	if content != "" {
		viewport := base.NewViewport(base.ViewportConfig{Content: scene.NewElement(scene.Passive(kit.NewParagraph(content, c.theme.Text)))})
		pane := &confirmationContentPane{viewport: viewport, form: formBody}
		body = pane.Element()
		placement = layout.Placement{Width: wideDialogWidth, Height: confirmDetailDialogHeight}
	}
	dialog = c.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   title,
			Content: body, CloseRequest: dismiss,
		},
		Scope:  c.theme.Scope(),
		Glyphs: c.glyphs,
		Where:  placement,
		Fit:    content != "",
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

package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const cancelLabel = "Cancel"

// confirmPrompt asks before an action. The question is the title of the dialog,
// and the content says what it is about.
type confirmPrompt struct {
	stack    *control.Stack
	theme    kit.Theme
	session  *sessionState
	dialog   *control.Dialog
	admitted func() bool
}

func (c *confirmPrompt) ask(question, action, content string, confirm func()) {
	c.askWhile(question, action, content, nil, confirm)
}

func (c *confirmPrompt) askWhile(question, action, content string, admitted func() bool, confirm func()) {
	c.chooseWhile(question, content, admitted, []confirmAction{{action, confirm}})
}

type confirmAction struct {
	label string
	apply func()
}

func (c *confirmPrompt) chooseWhile(question, content string, admitted func() bool, actions []confirmAction) {
	c.dismiss()
	generation := c.session.context
	options := []base.Option[int]{{Label: cancelLabel}}
	for i, action := range actions {
		options = append(options, base.Option[int]{Label: action.label, Value: i + 1})
	}
	choice := base.NewSelect(base.SelectConfig[int]{OptionsConfig: base.OptionsConfig[int]{
		Items: options, Look: c.theme, Row: control.DrawOption[int](c.theme),
	}})
	var dialog *control.Dialog
	dismiss := func() {
		if c.dialog == dialog {
			c.dismiss()
		}
	}
	form := kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []*base.Field{base.NewField(base.FieldConfig{Control: choice})},
			Submit: func(base.SubmissionID) (scene.ActionState, error) {
				if c.dialog != dialog {
					return scene.Unchanged, scene.ErrStale
				}
				dismiss()
				if chosen := choice.Value(); chosen != 0 && c.session.context.current(generation) && (admitted == nil || admitted()) {
					actions[chosen-1].apply()
				}
				return scene.Applied, nil
			},
		},
		Scope: c.theme.Scope(),
	})
	pane := control.NewContentForm(c.theme, kit.NewParagraph(content, c.theme.Text), form)
	dialog = c.stack.Dialog(control.DialogConfig{
		Title: question, Content: pane.Element(),
		Hints: func() []control.Hint { return append([]control.Hint{control.SubmitHint("choose")}, pane.Hints()...) },
		Act:   func(action keymap.Action) { form.Controller().Do(action) },
		Leave: "cancel", CloseRequest: dismiss,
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

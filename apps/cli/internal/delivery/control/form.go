package control

import (
	"errors"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// formGap sets a field apart from the label of the next.
const formGap = 1

type FormConfig struct {
	Title  string
	Fields []*base.Field
	// Verb is the word of the key that submits. A form without one only waits.
	Verb         func() string
	Submit       func(base.SubmissionID) (scene.ActionState, error)
	Leave, Note  string
	CloseRequest func()
}

// Form asks for values. Each field shows what is wrong with its answer, and the
// frame what is wrong with all of them.
func (stack *Stack) Form(config FormConfig) *Dialog {
	form := kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{Fields: config.Fields, Gap: formGap, Submit: config.Submit}, Scope: stack.Theme.Scope(),
	})
	return stack.Dialog(DialogConfig{
		Title: config.Title, Content: form.Element(), Columns: CompactDialogColumns,
		Hints: func() []Hint {
			if config.Verb == nil {
				return nil
			}
			return []Hint{SubmitHint(config.Verb())}
		},
		Act:  func(action keymap.Action) { form.Controller().Do(action) },
		Note: func() string { return config.Note }, Leave: config.Leave, CloseRequest: config.CloseRequest,
	})
}

func SubmitHint(label string) Hint {
	return Hint{Key: FirstKey(base.DefaultFormKeys(), base.Submit), Label: label, Action: base.Submit}
}

// DrawOption marks the option that is the answer.
func DrawOption[T comparable](theme kit.Theme) base.RowPainter[base.Option[T]] {
	return func(view base.RowView, row base.Row[base.Option[T]]) {
		mark := theme.Glyphs.Free
		if row.Taken {
			mark = theme.Glyphs.Taken
		}
		width, _ := view.Size()
		text.Of(mark+" "+row.Item.Label, view.Band(row.Selected)).
			Truncate(width, theme.Glyphs.Ellipsis).Draw(view.View, 0, 0)
	}
}

// LineField asks for one line of text under a label.
func LineField(label string, config base.EditorConfig, check func(string) error) (*base.Editor, *base.Field) {
	config.SingleLine = true
	editor := base.NewEditor(config)
	field := base.FieldConfig{Label: label, Control: editor}
	if check != nil {
		field.Check = func() error { return check(editor.Text()) }
	}
	return editor, base.NewField(field)
}

func Required(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("an answer is required")
	}
	return nil
}

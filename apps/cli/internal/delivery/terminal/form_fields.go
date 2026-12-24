package terminal

import (
	"errors"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// drawOption marks the option that is the answer.
func drawOption[T comparable](theme kit.Theme) base.RowPainter[base.Option[T]] {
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

// lineField asks for one line of text under a label.
func lineField(label string, config base.EditorConfig, check func(string) error) (*base.Editor, *base.Field) {
	config.SingleLine = true
	editor := base.NewEditor(config)
	field := base.FieldConfig{Label: label, Control: editor}
	if check != nil {
		field.Check = func() error { return check(editor.Text()) }
	}
	return editor, base.NewField(field)
}

func requiredText(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("an answer is required")
	}
	return nil
}

package terminal

import (
	"errors"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
)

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

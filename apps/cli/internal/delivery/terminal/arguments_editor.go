package terminal

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/kit"
)

const saveArguments keymap.Action = "save-arguments"

type argumentsEditor struct {
	dialog  *control.Dialog
	text    *base.Editor
	initial string
	// leaving is set while the next key that closes the editor discards the
	// changes.
	leaving bool
}

func (p *interruptPrompts) openApprovalArgumentEditor() {
	if p.approval == nil || len(p.approval.EditableFields) == 0 {
		return
	}
	p.dismissApprovalEditor()
	keys := base.DefaultEditorKeys()
	keys.Bind(base.InsertNewline, input.Chord{Code: input.Enter})
	initial := p.editableApprovalArguments()
	// A session of its own puts the caret at the top of the text.
	session := base.NewEditSession(base.EditSessionConfig{Initial: initial})
	editor := kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{Session: session, Keys: keys, Clipboard: p.clipboard}, Scope: p.Theme.Scope(),
	})
	e := &argumentsEditor{text: editor.Controller(), initial: initial}
	save := func(keymap.Action) bool {
		p.saveArguments(e)
		return true
	}
	var shortcuts keymap.Map
	shortcuts.Bind(saveArguments, input.Ctrl.Rune('s'))
	shortcuts.SetPressOnly(saveArguments, true)
	e.dialog = p.stack.Dialog(control.DialogConfig{
		Title:   "Edit tool arguments",
		Content: base.NewShortcuts(base.ShortcutsConfig{Content: editor.Element(), Keys: &shortcuts, First: true, Do: save}).Element(),
		Hints: func() []control.Hint {
			return []control.Hint{{Key: control.FirstKey(&shortcuts, saveArguments), Label: "save", Action: saveArguments}}
		},
		Act: func(action keymap.Action) { save(action) }, Leave: "cancel", CloseRequest: e.close,
		Dismissed: func() { p.approvalEditor = nil },
	})
	session.Subscribe(func(base.ChangeMap) {
		e.leaving = false
		e.dialog.Tell("")
	})
	p.approvalEditor = e
	e.dialog.Show()
}

func (e *argumentsEditor) close() {
	if !e.leaving && e.text.Text() != e.initial {
		e.leaving = true
		e.dialog.Tell("Press again to discard your changes")
		return
	}
	e.dialog.Dismiss()
}

func (p *interruptPrompts) saveArguments(e *argumentsEditor) {
	value := e.text.Text()
	if value == e.initial {
		e.dialog.Dismiss()
		return
	}
	override, err := conversation.ParseToolArgumentOverride([]byte(value))
	if err != nil {
		e.leaving = false
		e.dialog.Warn(argumentsProblem(value, err))
		return
	}
	e.dialog.Dismiss()
	p.reviewArguments(override)
}

func argumentsProblem(value string, err error) string {
	syntax, ok := errors.AsType[*jsontext.SyntacticError](err)
	if !ok {
		return err.Error()
	}
	line := 1 + strings.Count(value[:min(int(syntax.ByteOffset), len(value))], "\n")
	return fmt.Sprintf("Line %d is not valid JSON: %v", line, syntax.Err)
}

func (p *interruptPrompts) dismissApprovalEditor() {
	if p.approvalEditor != nil {
		p.approvalEditor.dialog.Dismiss()
	}
}

package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/kit"
)

// formGap sets a field apart from the label of the next.
const formGap = 1

type formDialogConfig struct {
	title string
	base.FormConfig
	// submit is the word of the key that submits. A form without one only waits.
	submit       func() string
	leave, note  string
	closeRequest func()
}

// form asks for values. Each field shows what is wrong with its answer, and the
// frame what is wrong with all of them.
func (w *workspaceScene) form(config formDialogConfig) *dialogFrame {
	form := kit.NewForm(kit.FormConfig{Behavior: config.FormConfig, Scope: w.theme.Scope()})
	return w.dialog(dialogConfig{
		title: config.title, content: form.Element(), columns: compactDialogColumns, rows: dialogRows, fitted: true,
		hints: func() []keyHint {
			if config.submit == nil {
				return nil
			}
			return []keyHint{submitHint(config.submit())}
		},
		act:  func(action keymap.Action) { form.Controller().Do(action) },
		note: func() string { return config.note }, leave: config.leave, closeRequest: config.closeRequest,
	})
}

func submitHint(label string) keyHint {
	return keyHint{key: firstKey(base.DefaultFormKeys(), base.Submit), label: label, action: base.Submit}
}

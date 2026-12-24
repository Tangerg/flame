package terminal

import (
	"context"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type pickerDialog[T any] struct {
	picker *picker[T]
	dialog *base.Dialog
}

type pickerDialogConfig[T any] struct {
	stack       *workspaceScene
	theme       kit.Theme
	title       string
	search      string
	source      func(context.Context, string, func(base.Matches[T]))
	key         func(T) string
	where       layout.Placement
	footer      scene.Element
	label       func(T) string
	detail      func(T) string
	preview     func(T, int) kit.Stack
	previewRows int
	choose      func(T)
	// keys run do before the search field reads them.
	keys      *keymap.Map
	do        func(keymap.Action) bool
	dismissed func()
}

func newPickerDialog[T any](cfg pickerDialogConfig[T]) *pickerDialog[T] {
	d := &pickerDialog[T]{}
	d.picker = newPicker(cfg.theme, pickerConfig[T]{
		footer:      cfg.footer,
		placeholder: cfg.search, source: cfg.source, key: cfg.key, label: cfg.label, detail: cfg.detail,
		preview: cfg.preview, previewRows: cfg.previewRows,
		choose: func(item T) {
			if !d.dialog.Open() {
				return
			}
			d.dialog.Dismiss()
			cfg.choose(item)
		},
	})
	content := d.picker.Element()
	if cfg.keys != nil {
		content = base.NewShortcuts(base.ShortcutsConfig{Content: content, Keys: cfg.keys, Do: cfg.do, First: true}).Element()
	}
	d.dialog = cfg.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{Title: cfg.title, Content: content, Dismissed: cfg.dismissed},
		Scope:    cfg.theme.Scope(),
		Where:    cfg.where,
		Fit:      cfg.source == nil,
	})
	return d
}

func (d *pickerDialog[T]) show(items []T) {
	d.picker.List().SetItems(items)
	d.search()
}

// search opens a dialog whose source finds the items.
func (d *pickerDialog[T]) search() {
	d.picker.Reset()
	d.dialog.Show()
}

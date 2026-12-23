package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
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
	glyphs      kit.Glyphs
	title       string
	search      string
	source      func(string, func(string, []T, error)) func()
	status      func(bool, error)
	same        func(T, T) bool
	where       layout.Placement
	footer      scene.Element
	label       func(T) string
	detail      func(T) string
	preview     func(T, int) kit.Stack
	previewRows int
	key         func(input.Key) bool
	choose      func(T)
	dismissed   func()
}

func newPickerDialog[T any](cfg pickerDialogConfig[T]) *pickerDialog[T] {
	d := &pickerDialog[T]{}
	d.picker = newPicker(cfg.theme, cfg.glyphs, pickerConfig[T]{
		footer:      cfg.footer,
		placeholder: cfg.search, source: cfg.source, status: cfg.status, same: cfg.same, label: cfg.label, detail: cfg.detail,
		preview: cfg.preview, previewRows: cfg.previewRows,
		choose: func(item T) {
			if !d.dialog.Open() {
				return
			}
			d.dialog.Dismiss()
			cfg.choose(item)
		},
	})
	keys := base.DefaultListKeys()
	keys.Bind(base.SelectPrev, input.Ctrl.Rune('p'))
	keys.Bind(base.SelectNext, input.Ctrl.Rune('n'))
	d.picker.Filter().SetKeys(keys)
	d.dialog = cfg.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   cfg.title,
			Content: d.picker.Element(),
			Preview: func(event scene.Event) scene.EventResult {
				key, ok := event.Input().(input.Key)
				return event.Result(ok && cfg.key != nil && key.Down() && cfg.key(key))
			},
			Dismissed: func() {
				d.picker.Stop()
				if cfg.dismissed != nil {
					cfg.dismissed()
				}
			},
		},
		Scope:  cfg.theme.Scope(),
		Glyphs: cfg.glyphs,
		Where:  cfg.where,
		Fit:    cfg.preview != nil,
	})
	return d
}

func (d *pickerDialog[T]) show(items []T) {
	d.picker.SetItems(items)
	d.picker.Reset()
	d.dialog.Show()
}

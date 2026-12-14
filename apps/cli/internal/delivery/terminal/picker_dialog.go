package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/kit"
)

type pickerDialog[T any] struct {
	picker *picker[T]
	dialog *base.Dialog
}

type pickerDialogConfig[T any] struct {
	stack     *workspaceScene
	theme     kit.Theme
	glyphs    kit.Glyphs
	title     string
	search    string
	source    func(string, func(string, []T, error)) func()
	status    func(bool, error)
	same      func(T, T) bool
	where     layout.Placement
	label     func(T) string
	detail    func(T) string
	choose    func(T)
	dismissed func()
}

func newPickerDialog[T any](cfg pickerDialogConfig[T]) *pickerDialog[T] {
	d := &pickerDialog[T]{}
	d.picker = newPicker(cfg.theme, cfg.glyphs, pickerConfig[T]{
		placeholder: cfg.search, source: cfg.source, status: cfg.status, same: cfg.same, label: cfg.label, detail: cfg.detail,
		choose: func(item T) {
			if !d.dialog.Open() {
				return
			}
			d.dialog.Dismiss()
			cfg.choose(item)
		},
	})
	d.dialog = cfg.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   cfg.title,
			Content: d.picker.Element(),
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
	})
	return d
}

func (d *pickerDialog[T]) show(items []T) {
	d.picker.SetItems(items)
	d.picker.Reset()
	d.dialog.Show()
}

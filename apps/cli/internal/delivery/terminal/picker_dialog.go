package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/kit"
)

type pickerDialog[T any] struct {
	picker *picker[T]
	dialog *presentationDialog
}

type pickerDialogConfig[T any] struct {
	stack     *workspaceScene
	theme     kit.Theme
	glyphs    kit.Glyphs
	title     string
	search    string
	where     layout.Placement
	label     func(T) string
	detail    func(T) string
	choose    func(T)
	dismissed func()
}

func newPickerDialog[T any](cfg pickerDialogConfig[T]) *pickerDialog[T] {
	d := &pickerDialog[T]{}
	d.picker = newPicker(cfg.theme, cfg.glyphs, pickerConfig[T]{
		placeholder: cfg.search, label: cfg.label, detail: cfg.detail,
		choose: func(item T) {
			if !d.dialog.Open() {
				return
			}
			d.dismiss(cfg.dismissed)
			cfg.choose(item)
		},
	})
	d.dialog = newPresentationDialog(cfg.stack, kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   cfg.title,
			Content: d.picker.Element(),
		},
		Scope:  cfg.theme.Scope(),
		Glyphs: cfg.glyphs,
		Where:  cfg.where,
	})
	d.picker.cancel = func() { d.dismiss(cfg.dismissed) }
	return d
}

func (d *pickerDialog[T]) dismiss(dismissed func()) {
	if dismissed != nil {
		dismissed()
	}
	d.dialog.Dismiss()
}

func (d *pickerDialog[T]) show(items []T) {
	d.picker.Reset()
	d.picker.SetItems(items)
	d.dialog.Show()
}

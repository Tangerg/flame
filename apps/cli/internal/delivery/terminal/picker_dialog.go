package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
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
	preview   func(T) []text.Line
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
	content := d.picker.Element()
	if cfg.preview != nil {
		content = d.picker.withPreview(cfg.preview)
	}
	d.dialog = cfg.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   cfg.title,
			Content: content,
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

func (p *picker[T]) withPreview(lines func(T) []text.Line) scene.Element {
	preview := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		item, ok := p.Current()
		if !ok {
			return
		}
		w, h := frame.Size()
		text.Of(p.glyphs.Rule, p.theme.Divider).Tile(frame.View, 0)
		for i, line := range lines(item) {
			if i+1 >= h {
				break
			}
			line.Truncate(w, p.glyphs.Ellipsis).Draw(frame.View, 0, i+1)
		}
	}})
	return scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: p.Element()}, {Element: preview}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			rows := 0
			if space.Y >= 9 {
				rows = min(5, space.Y/3)
			}
			return []image.Rectangle{grid.Area(0, 0, space.X, space.Y-rows), grid.Area(0, space.Y-rows, space.X, rows)}
		},
	}).Element()
}

func (d *pickerDialog[T]) show(items []T) {
	d.picker.SetItems(items)
	d.picker.Reset()
	d.dialog.Show()
}

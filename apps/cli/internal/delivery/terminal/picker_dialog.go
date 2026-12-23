package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const pickerPreviewRows = 4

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
	footer    scene.Element
	label     func(T) string
	detail    func(T) string
	preview   func(T, int) []text.Line
	key       func(input.Key) bool
	choose    func(T)
	dismissed func()
}

func newPickerDialog[T any](cfg pickerDialogConfig[T]) *pickerDialog[T] {
	d := &pickerDialog[T]{}
	d.picker = newPicker(cfg.theme, cfg.glyphs, pickerConfig[T]{
		footer:      cfg.footer,
		placeholder: cfg.search, source: cfg.source, status: cfg.status, same: cfg.same, label: cfg.label, detail: cfg.detail,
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
	content := d.picker.Element()
	if cfg.preview != nil {
		content = d.picker.withPreview(cfg.preview)
	}
	d.dialog = cfg.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   cfg.title,
			Content: content,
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

// pickerRows sizes for the unfiltered list so typing never moves the search field.
func pickerRows(items int) int { return 3 + max(items, 1) }

func (p *picker[T]) withPreview(lines func(T, int) []text.Line) scene.Element {
	const maxPreviewRows = pickerPreviewRows + 1
	listRows := func() int { return pickerRows(p.Filter().Len()) }
	preview := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		item, ok := p.Current()
		if !ok {
			return
		}
		w, h := frame.Size()
		text.Of(p.glyphs.Rule, p.theme.Divider).Tile(frame.View, 0)
		for i, line := range lines(item, w) {
			if i+1 >= h {
				break
			}
			line.Truncate(w, p.glyphs.Ellipsis).Draw(frame.View, 0, i+1)
		}
	}})
	return scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{Measure: layout.MeasureRows(func(int) int {
			return listRows() + maxPreviewRows
		})},
		Items: []scene.Item{{Element: p.Element()}, {Element: preview}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			rows := 0
			if space.Y >= 7 {
				rows = min(maxPreviewRows, max(space.Y/3, space.Y-listRows()))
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

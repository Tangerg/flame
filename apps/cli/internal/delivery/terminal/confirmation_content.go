package terminal

import (
	"fmt"
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// confirmationContentPane keeps a form in place below content of any length.
type confirmationContentPane struct {
	theme    kit.Theme
	viewport *base.Viewport
	form     *kit.Form
	// gap sets the form's key hints apart from its fields.
	gap   int
	group *scene.Group
}

// The row below the content also says how much of it is out of view.
const contentFooterRows = 1

func newConfirmationContent(theme kit.Theme, content grid.Drawable, form *kit.Form) *confirmationContentPane {
	p := &confirmationContentPane{
		theme: theme, form: form, gap: 1,
		viewport: base.NewViewport(base.ViewportConfig{Content: scene.NewElement(scene.Passive(content))}),
	}
	p.viewport.Element().SetFocusable(func() bool { return false })
	p.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: p.viewport.Element()}, {Element: form.Element()}},
		Element: scene.ElementConfig{
			Measure: layout.MeasureRows(p.HeightForWidth), Paint: p.drawPosition, Preview: p.scroll,
		},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			rows := p.contentRows(space)
			return []image.Rectangle{
				grid.Area(0, 0, space.X, rows),
				image.Rect(0, min(rows+contentFooterRows, space.Y), space.X, space.Y),
			}
		},
	})
	return p
}

func (p *confirmationContentPane) Element() scene.Element { return p.group.Element() }

func (p *confirmationContentPane) HeightForWidth(width int) int {
	return p.viewport.HeightForWidth(width) + contentFooterRows + p.form.HeightForWidth(width) + p.gap
}

func (p *confirmationContentPane) contentRows(space image.Point) int {
	return max(space.Y-contentFooterRows-p.form.HeightForWidth(space.X)-p.gap, min(space.Y, 1))
}

func (p *confirmationContentPane) drawPosition(frame scene.Frame) {
	width, height := frame.Size()
	rows, total := p.contentRows(image.Pt(width, height)), p.viewport.HeightForWidth(width)
	if total <= rows || rows >= height {
		return
	}
	start := p.viewport.Scroll().Resolve(total, rows)
	kit.Split{
		Start: text.Of("pgup/pgdn scroll", p.theme.Muted),
		End:   text.Of(fmt.Sprintf("%d–%d/%d", start+1, start+rows, total), p.theme.Muted),
	}.Draw(frame.View.Sub(grid.Area(0, rows, width, 1)))
}

func (p *confirmationContentPane) scroll(event scene.Event) scene.EventResult {
	key, ok := event.Input().(input.Key)
	if !ok || !key.Down() {
		return scene.EventResult{}
	}
	switch {
	case key.Is(input.PageUp, 0):
		return scene.EventResult{Consumed: p.viewport.Do(base.ScrollPageUp)}
	case key.Is(input.PageDown, 0):
		return scene.EventResult{Consumed: p.viewport.Do(base.ScrollPageDown)}
	}
	return scene.EventResult{}
}

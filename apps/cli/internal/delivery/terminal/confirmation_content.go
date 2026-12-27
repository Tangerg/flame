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
	theme           kit.Theme
	viewport        *base.Viewport
	form            *kit.Form
	scrolls         bool
	positionOnFrame bool
	group           *scene.Group
}

// The row below the content also says how much of it is out of view.
const contentFooterRows = 1

var scrollHint = keyHint{key: "pgup/pgdn", label: "scroll"}

func newConfirmationContent(theme kit.Theme, content grid.Drawable, form *kit.Form) *confirmationContentPane {
	p := &confirmationContentPane{
		theme: theme, form: form,
		viewport: base.NewViewport(base.ViewportConfig{Content: scene.NewElement(scene.Passive(content))}),
	}
	p.viewport.Element().SetFocusable(func() bool { return false })
	p.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: p.viewport.Element()}, {Element: form.Element()}},
		Element: scene.ElementConfig{
			Measure: layout.MeasureRows(p.HeightForWidth), Paint: p.drawPosition, Shortcut: onKey(p.scroll),
		},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			rows := p.contentRows(space.Point)
			p.scrolls = p.viewport.HeightForWidth(space.X) > rows
			return []image.Rectangle{
				grid.Area(0, 0, space.X, rows),
				image.Rect(0, min(rows+p.gap(), space.Y), space.X, space.Y),
			}
		},
	})
	return p
}

func (p *confirmationContentPane) Element() scene.Element { return p.group.Element() }

func (p *confirmationContentPane) HeightForWidth(width int) int {
	return p.viewport.HeightForWidth(width) + contentFooterRows + p.form.HeightForWidth(width)
}

func (p *confirmationContentPane) gap() int {
	if p.positionOnFrame {
		return 0
	}
	return contentFooterRows
}

func (p *confirmationContentPane) contentRows(space image.Point) int {
	return max(space.Y-p.gap()-p.form.HeightForWidth(space.X), min(space.Y, 1))
}

func visibleRows(start, rows, total int) string {
	if rows == 1 {
		return fmt.Sprintf("%d/%d", start+1, total)
	}
	return fmt.Sprintf("%d–%d/%d", start+1, min(start+rows, total), total)
}

func (p *confirmationContentPane) drawPosition(frame scene.Frame) {
	width, height := frame.Size()
	if p.positionOnFrame {
		return
	}
	rows, total := p.contentRows(image.Pt(width, height)), p.viewport.HeightForWidth(width)
	if total <= rows || rows >= height {
		return
	}
	start := p.viewport.Scroll().Resolve(total, rows)
	kit.Split{End: text.Of(visibleRows(start, rows, total), p.theme.Muted)}.
		Draw(frame.View.Sub(grid.Area(0, rows, width, 1)))
}

// The border paints before the viewport lays out, including after a resize.
func (p *confirmationContentPane) footer(space image.Point) string {
	if !p.positionOnFrame {
		return ""
	}
	rows, total := p.contentRows(space), p.viewport.HeightForWidth(space.X)
	if rows == 0 || total <= rows {
		return ""
	}
	start := p.viewport.Scroll().Resolve(total, rows)
	label := " " + visibleRows(start, rows, total) + " "
	key := "pgdn"
	if start+rows == total {
		key = "pgup"
	}
	for _, hint := range []string{scrollHint.key, key} {
		if text.Width(label+hint+" ") <= space.X {
			return label + hint + " "
		}
	}
	return label
}

// hints names the keys that reach what is out of view.
func (p *confirmationContentPane) hints() []keyHint {
	if !p.scrolls || p.positionOnFrame {
		return nil
	}
	return []keyHint{scrollHint}
}

func (p *confirmationContentPane) scroll(key input.Key) bool {
	switch {
	case key.Is(input.PageUp, 0):
		return p.viewport.Do(base.ScrollPageUp)
	case key.Is(input.PageDown, 0):
		return p.viewport.Do(base.ScrollPageDown)
	}
	return false
}

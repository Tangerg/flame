package control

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

// ContentForm keeps a form in place below content of any length.
type ContentForm struct {
	Theme           kit.Theme
	viewport        *base.Viewport
	form            *kit.Form
	scrolls         bool
	PositionOnFrame bool
	group           *scene.Group
}

// The row below the content also says how much of it is out of view.
const ContentFooterRows = 1

var ScrollHint = Hint{Key: "pgup/pgdn", Label: "scroll"}

func NewContentForm(theme kit.Theme, content grid.Drawable, form *kit.Form) *ContentForm {
	p := &ContentForm{
		Theme: theme, form: form,
		viewport: base.NewViewport(base.ViewportConfig{Content: scene.NewElement(scene.Passive(content))}),
	}
	p.viewport.Element().SetFocusable(func() bool { return false })
	p.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: p.viewport.Element()}, {Element: form.Element()}},
		Element: scene.ElementConfig{
			Measure: layout.MeasureRows(p.HeightForWidth), Paint: p.drawPosition, Shortcut: OnKey(p.scroll),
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

func (p *ContentForm) Element() scene.Element { return p.group.Element() }

func (p *ContentForm) HeightForWidth(width int) int {
	return p.viewport.HeightForWidth(width) + ContentFooterRows + p.form.HeightForWidth(width)
}

func (p *ContentForm) gap() int {
	if p.PositionOnFrame {
		return 0
	}
	return ContentFooterRows
}

func (p *ContentForm) contentRows(space image.Point) int {
	return max(space.Y-p.gap()-p.form.HeightForWidth(space.X), min(space.Y, 1))
}

func RowsShown(start, rows, total int) string {
	if rows == 1 {
		return fmt.Sprintf("%d/%d", start+1, total)
	}
	return fmt.Sprintf("%d–%d/%d", start+1, min(start+rows, total), total)
}

func (p *ContentForm) drawPosition(frame scene.Frame) {
	width, height := frame.Size()
	if p.PositionOnFrame {
		return
	}
	rows, total := p.contentRows(image.Pt(width, height)), p.viewport.HeightForWidth(width)
	if total <= rows || rows >= height {
		return
	}
	start := p.viewport.Scroll().Resolve(total, rows)
	kit.Split{End: text.Of(RowsShown(start, rows, total), p.Theme.Muted)}.
		Draw(frame.View.Sub(grid.Area(0, rows, width, 1)))
}

// The border paints before the viewport lays out, including after a resize.
func (p *ContentForm) Footer(space image.Point) string {
	if !p.PositionOnFrame {
		return ""
	}
	rows, total := p.contentRows(space), p.viewport.HeightForWidth(space.X)
	if rows == 0 || total <= rows {
		return ""
	}
	start := p.viewport.Scroll().Resolve(total, rows)
	label := " " + RowsShown(start, rows, total) + " "
	key := "pgdn"
	if start+rows == total {
		key = "pgup"
	}
	for _, hint := range []string{ScrollHint.Key, key} {
		if text.Width(label+hint+" ") <= space.X {
			return label + hint + " "
		}
	}
	return label
}

// Hints names the keys that reach what is out of view.
func (p *ContentForm) Hints() []Hint {
	if !p.scrolls || p.PositionOnFrame {
		return nil
	}
	return []Hint{ScrollHint}
}

func (p *ContentForm) scroll(key input.Key) bool {
	switch {
	case key.Is(input.PageUp, 0):
		return p.viewport.Do(base.ScrollPageUp)
	case key.Is(input.PageDown, 0):
		return p.viewport.Do(base.ScrollPageDown)
	}
	return false
}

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

const (
	// choiceGap sets what follows the label of a choice apart from it.
	choiceGap = 2
	// A narrower inline answer would cut into its choice label.
	wordsMinColumns = 20
)

// choiceRows are the options of a request, one per row.
type choiceRows interface {
	base.Control
	Len() int
	Selected() int
	Select(row int)
	Move(rows int)
	Scroll() *base.Scroll
	MaxRows() int
	SetMaxRows(rows int)
	HeightForWidth(width int) int
}

// wordedChoices places the written answer beside its choice, or below
// the list when sharing the row would hide the selected choice.
type wordedChoices struct {
	choiceRows
	// words is nil if no choice takes any.
	words *base.Editor
	// wordsRow is the row for the words, or a negative number. label is the
	// width of what they follow there.
	wordsRow func() int
	label    func(row, width int) int
	group    *scene.Group
}

func (w *wordedChoices) mount(theme kit.Theme) {
	prompt := text.Of(theme.Glyphs.Prompt(), theme.Accent)
	items := []scene.Item{{Element: w.choiceRows.Element()}}
	if w.words != nil {
		w.words.Session().Subscribe(func(base.ChangeMap) {
			if w.takesWords() {
				w.reveal()
			}
		})
		w.words.Element().SetFocusable(func() bool { return w.wordsRow() >= 0 })
		items = append(items, scene.Item{Element: scene.NewGroup(scene.GroupConfig{
			Overlay: true, Items: []scene.Item{{Element: w.words.Element()}},
			Element: scene.ElementConfig{FocusChanged: func(within bool) {
				if row := w.wordsRow(); within && row >= 0 {
					w.Select(row)
					w.reveal()
				}
			}},
		}).Element()})
	}
	w.group = scene.NewGroup(scene.GroupConfig{
		Items: items, Element: scene.ElementConfig{
			Measure: layout.MeasureRows(w.HeightForWidth),
			Paint: func(frame scene.Frame) {
				if width, height := frame.Size(); height > 0 && w.below(width) {
					prompt.Draw(frame.View, 0, height-1)
				}
			},
		},
		Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
			areas := make([]image.Rectangle, len(items))
			areas[0] = image.Rectangle{Max: space.Point}
			if w.words == nil {
				return areas
			}
			if w.below(space.X) {
				areas[0].Max.Y = max(0, space.Y-1)
				areas[1] = grid.Area(prompt.Width(), areas[0].Max.Y, space.X-prompt.Width(), 1)
				return areas
			}
			row := w.wordsRow()
			column, shown := w.wordsColumn(row, space.X)
			y := row - w.Scroll().Resolve(w.Len(), space.Y)
			if shown && y >= 0 && y < space.Y {
				areas[1] = grid.Area(column, y, space.X-column, 1)
			}
			return areas
		},
	})
}

func (w *wordedChoices) Element() scene.Element { return w.group.Element() }

func (w *wordedChoices) Revision() uint64 {
	revision := w.choiceRows.Revision()
	if w.words != nil {
		revision += w.words.Revision()
	}
	return revision
}

func (w *wordedChoices) below(width int) bool {
	if !w.takesWords() {
		return false
	}
	_, fits := w.wordsColumn(w.Selected(), width)
	return !fits
}

func (w *wordedChoices) HeightForWidth(width int) int {
	height := w.choiceRows.HeightForWidth(width)
	if w.below(width) {
		height++
	}
	return height
}

// wordsColumn is where the words begin in a row that has them.
func (w *wordedChoices) wordsColumn(row, width int) (column int, shown bool) {
	if w.words == nil || row < 0 || row != w.wordsRow() {
		return 0, false
	}
	column = w.label(row, width) + choiceGap
	return column, width-column >= wordsMinColumns
}

// labelView is the part of a row that its words leave to the choice.
func (w *wordedChoices) labelView(view base.RowView, row int) base.RowView {
	width, _ := view.Size()
	if column, shown := w.wordsColumn(row, width); shown {
		view.View = view.Sub(grid.Area(0, 0, column-1, 1))
	}
	return view
}

// takesWords reports whether text typed on the current choice belongs to its
// words.
func (w *wordedChoices) takesWords() bool {
	return w.words != nil && w.wordsRow() >= 0 && w.wordsRow() == w.Selected()
}

// fit shows up to rows of the choices and keeps the current one among them.
func (w *wordedChoices) fit(rows int) {
	if rows = min(max(rows, 1), w.Len()); rows != w.MaxRows() {
		w.SetMaxRows(rows)
		w.Scroll().Reveal(w.Selected(), w.Selected())
	}
}

// The wheel can move away from the active choice. Bring it back on edits
// even when the edit does not move the cursor in the list.
func (w *wordedChoices) reveal() {
	if row := w.Selected(); row >= 0 && !w.shows(row) {
		w.Scroll().Reveal(row, row)
	}
}

// shows answers for the frame being drawn, which may be the first one after a
// resize.
func (w *wordedChoices) shows(row int) bool {
	top := w.Scroll().Resolve(w.Len(), w.MaxRows())
	return row >= top && row < top+w.MaxRows()
}

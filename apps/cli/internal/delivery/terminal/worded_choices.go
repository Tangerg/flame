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
// the list when the field and choice no longer fit together.
type wordedChoices struct {
	choiceRows
	// words is nil if no choice takes any.
	words *base.Editor
	// wordsRow is the choice that owns the text, or a negative number.
	wordsRow func() int
	// A checked option can still contribute its text when another row has focus.
	checked       func() bool
	prompt        text.Line
	maxAnswerRows int
	viewport      scene.Snapshot[draftViewport]
	label         func(row, width int) int
	group         *scene.Group
}

func (w *wordedChoices) mount(theme kit.Theme) {
	w.prompt = text.Of(theme.Glyphs.Prompt(), theme.Accent)
	items := []scene.Item{{Element: w.choiceRows.Element()}}
	if w.words != nil {
		w.words.Session().Subscribe(func(base.ChangeMap) {
			if w.takesWords() {
				w.reveal()
			}
		})
		w.words.Element().SetFocusable(func() bool { return w.wordsRow() >= 0 })
		items = append(items, scene.Item{Element: w.editor()})
	}
	w.group = scene.NewGroup(scene.GroupConfig{
		Items: items, Element: scene.ElementConfig{
			Measure: layout.MeasureRows(w.HeightForWidth),
			Paint:   func(frame scene.Frame) { w.drawAnswerPrompt(frame, theme) },
		},
		Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
			areas := make([]image.Rectangle, len(items))
			areas[0] = image.Rectangle{Max: space.Point}
			if w.words == nil {
				return areas
			}
			if rows, _ := w.answerHeight(space.X); rows > 0 {
				areas[0].Max.Y = max(0, space.Y-rows)
				areas[1] = grid.Area(w.prompt.Width(), areas[0].Max.Y, space.X-w.prompt.Width(), space.Y-areas[0].Max.Y)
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

func (w *wordedChoices) drawAnswerPrompt(frame scene.Frame, theme kit.Theme) {
	width, height := frame.Size()
	rows, total := w.answerHeight(width)
	if rows == 0 || height == 0 {
		return
	}
	y := max(0, height-rows)
	if total <= rows {
		if w.takesWords() {
			w.prompt.Draw(frame.View, 0, y)
		}
		return
	}
	style := theme.Accent
	if !w.takesWords() {
		style = theme.Muted
	}
	offset := w.words.Scroll().Resolve(total, rows)
	if rows == 1 && offset > 0 && offset < total-1 {
		frame.Text(0, y, fitPromptLabel(w.prompt.Width(), theme.Glyphs.Ellipsis, "+"), style)
		return
	}
	if offset > 0 {
		frame.Text(0, y, theme.Glyphs.Ascending, style)
	}
	if offset+rows < total {
		frame.Text(0, height-1, theme.Glyphs.Descending, style)
	}
}

func (w *wordedChoices) editor() scene.Element {
	words := w.words
	draw := func(frame scene.Frame) {
		view := draftViewport{}
		if !w.choiceRows.Element().Focused() {
			view = draftViewport{field: frame.Bounds().Size(), revision: words.Revision()}
		}
		w.viewport.Stage(frame, view)
		words.Draw(frame)
	}
	return scene.NewGroup(scene.GroupConfig{
		Overlay: true, Items: []scene.Item{{Element: words.Element(), Paint: draw}},
		Element: scene.ElementConfig{
			Preview: func(e scene.Event) scene.EventResult {
				if paste, ok := e.Input().(input.Paste); ok && !words.SingleLine() && words.Element().Focused() {
					words.Insert(text.SingleLine(paste.Text))
					return e.Result(true)
				}
				return e.Result(false)
			},
			FocusChanged: func(within bool) {
				// Returning to the choices reveals the start of a checked answer.
				// Opening details must leave the editor's viewport alone.
				if !within && w.choiceRows.Element().Focused() && !words.SingleLine() {
					words.Scroll().ToTop()
				}
				if row := w.wordsRow(); within && row >= 0 {
					w.Select(row)
					w.reveal()
				}
			},
		},
	}).Element()
}

func (w *wordedChoices) Element() scene.Element { return w.group.Element() }

func (w *wordedChoices) Revision() uint64 {
	revision := w.choiceRows.Revision()
	if w.words != nil {
		revision += w.words.Revision()
	}
	return revision
}

// answerHeight measures the field below the list. Inline editors add no rows.
func (w *wordedChoices) answerHeight(width int) (visible, total int) {
	if !w.takesWords() && (w.checked == nil || !w.checked()) {
		return 0, 0
	}
	if _, fits := w.wordsColumn(w.wordsRow(), width); fits {
		return 0, 0
	}
	total = w.words.HeightForWidth(max(1, width-w.prompt.Width()))
	return min(max(1, w.maxAnswerRows), total), total
}

func (w *wordedChoices) HeightForWidth(width int) int {
	rows, _ := w.answerHeight(width)
	return w.choiceRows.HeightForWidth(width) + rows
}

func (w *wordedChoices) reflow(width int) {
	if w.words == nil || w.words.SingleLine() || !w.words.Element().Focused() {
		return
	}
	if rows, _ := w.answerHeight(width); rows > 0 {
		w.viewport.Value().reflow(w.words, image.Pt(width-w.prompt.Width(), rows))
	}
}

// wordsColumn is where the words begin in a row that has them.
func (w *wordedChoices) wordsColumn(row, width int) (column int, shown bool) {
	if w.words == nil || row < 0 || row != w.wordsRow() {
		return 0, false
	}
	column = w.label(row, width) + choiceGap
	room := width - column
	if room < wordsMinColumns {
		return 0, false
	}
	if w.words.SingleLine() {
		return column, true
	}
	// Leave a cell for the caret without wrapping the full answer at a second width.
	line := text.Line{{Text: w.words.Text()}}
	return column, line.OffsetAt(room-1) == line.ByteLen()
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

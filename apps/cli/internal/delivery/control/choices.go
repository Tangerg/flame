package control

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
	// ChoiceGap sets what follows the label of a choice apart from it.
	ChoiceGap = 2
	// A narrower inline answer would cut into its choice label.
	wordsMinColumns = 20
)

// Options are the options of a request, one per row.
type Options interface {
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

// Choices places the written answer beside its choice, or below
// the list when the field and choice no longer fit together.
type Choices struct {
	Options
	// Words is nil if no choice takes any.
	Words *base.Editor
	// WordsRow is the choice that owns the text, or a negative number.
	WordsRow func() int
	// A checked option can still contribute its text when another row has focus.
	Checked       func() bool
	prompt        text.Line
	MaxAnswerRows int
	view          EditorView
	Label         func(row, width int) int
	group         *scene.Group
}

func (w *Choices) Mount(theme kit.Theme) {
	w.prompt = text.Of(theme.Glyphs.Prompt(), theme.Accent)
	items := []scene.Item{{Element: w.Options.Element()}}
	if w.Words != nil {
		w.Words.Session().Subscribe(func(base.ChangeMap) {
			if w.TakesWords() {
				w.Reveal()
			}
		})
		w.Words.Element().SetFocusable(func() bool { return w.WordsRow() >= 0 })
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
			if w.Words == nil {
				return areas
			}
			if rows, _ := w.AnswerHeight(space.X); rows > 0 {
				areas[0].Max.Y = max(0, space.Y-rows)
				areas[1] = grid.Area(w.prompt.Width(), areas[0].Max.Y, space.X-w.prompt.Width(), space.Y-areas[0].Max.Y)
				return areas
			}
			row := w.WordsRow()
			column, shown := w.WordsColumn(row, space.X)
			y := row - w.Scroll().Resolve(w.Len(), space.Y)
			if shown && y >= 0 && y < space.Y {
				areas[1] = grid.Area(column, y, space.X-column, 1)
			}
			return areas
		},
	})
}

func (w *Choices) drawAnswerPrompt(frame scene.Frame, theme kit.Theme) {
	width, height := frame.Size()
	rows, total := w.AnswerHeight(width)
	if rows == 0 || height == 0 {
		return
	}
	y := max(0, height-rows)
	if total <= rows {
		if w.TakesWords() {
			w.prompt.Draw(frame.View, 0, y)
		}
		return
	}
	style := theme.Accent
	if !w.TakesWords() {
		style = theme.Muted
	}
	offset := w.Words.Scroll().Resolve(total, rows)
	if rows == 1 && offset > 0 && offset < total-1 {
		frame.Text(0, y, FitLabel(w.prompt.Width(), theme.Glyphs.Ellipsis, "+"), style)
		return
	}
	if offset > 0 {
		frame.Text(0, y, theme.Glyphs.Ascending, style)
	}
	if offset+rows < total {
		frame.Text(0, height-1, theme.Glyphs.Descending, style)
	}
}

func (w *Choices) editor() scene.Element {
	words := w.Words
	draw := func(frame scene.Frame) {
		// The choices show the start of an answer, wherever the user was in it.
		if w.Options.Element().Focused() {
			w.view.painted.Stage(frame, paintedEditor{})
			words.Draw(frame)
			return
		}
		w.view.Draw(frame, words)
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
				if !within && w.Options.Element().Focused() && !words.SingleLine() {
					words.Scroll().ToTop()
				}
				if row := w.WordsRow(); within && row >= 0 {
					w.Select(row)
					w.Reveal()
				}
			},
		},
	}).Element()
}

func (w *Choices) Element() scene.Element { return w.group.Element() }

func (w *Choices) Revision() uint64 {
	revision := w.Options.Revision()
	if w.Words != nil {
		revision += w.Words.Revision()
	}
	return revision
}

// AnswerHeight measures the field below the list. Inline editors add no rows.
func (w *Choices) AnswerHeight(width int) (visible, total int) {
	if !w.TakesWords() && (w.Checked == nil || !w.Checked()) {
		return 0, 0
	}
	if _, fits := w.WordsColumn(w.WordsRow(), width); fits {
		return 0, 0
	}
	total = w.Words.HeightForWidth(max(1, width-w.prompt.Width()))
	return min(max(1, w.MaxAnswerRows), total), total
}

func (w *Choices) HeightForWidth(width int) int {
	rows, _ := w.AnswerHeight(width)
	return w.Options.HeightForWidth(width) + rows
}

func (w *Choices) Reflow(width int) {
	if w.Words == nil || w.Words.SingleLine() || !w.Words.Element().Focused() {
		return
	}
	if rows, _ := w.AnswerHeight(width); rows > 0 {
		w.view.Reflow(w.Words, image.Pt(width-w.prompt.Width(), rows))
	}
}

// WordsColumn is where the words begin in a row that has them.
func (w *Choices) WordsColumn(row, width int) (column int, shown bool) {
	if w.Words == nil || row < 0 || row != w.WordsRow() {
		return 0, false
	}
	column = w.Label(row, width) + ChoiceGap
	room := width - column
	if room < wordsMinColumns {
		return 0, false
	}
	if w.Words.SingleLine() {
		return column, true
	}
	// Leave a cell for the caret without wrapping the full answer at a second width.
	line := text.Line{{Text: w.Words.Text()}}
	return column, line.OffsetAt(room-1) == line.ByteLen()
}

// LabelView is the part of a row that its words leave to the choice.
func (w *Choices) LabelView(view base.RowView, row int) base.RowView {
	width, _ := view.Size()
	if column, shown := w.WordsColumn(row, width); shown {
		view.View = view.Sub(grid.Area(0, 0, column-1, 1))
	}
	return view
}

// TakesWords reports whether text typed on the current choice belongs to its
// words.
func (w *Choices) TakesWords() bool {
	return w.Words != nil && w.WordsRow() >= 0 && w.WordsRow() == w.Selected()
}

// Fit shows up to rows of the choices and keeps the current one among them.
func (w *Choices) Fit(rows int) {
	if rows = min(max(rows, 1), w.Len()); rows != w.MaxRows() {
		w.SetMaxRows(rows)
		w.Scroll().Reveal(w.Selected(), w.Selected())
	}
}

// The wheel can move away from the active choice. Bring it back on edits
// even when the edit does not move the cursor in the list.
func (w *Choices) Reveal() {
	if row := w.Selected(); row >= 0 && !w.Shows(row) {
		w.Scroll().Reveal(row, row)
	}
}

// Shows answers for the frame being drawn, which may be the first one after a
// resize.
func (w *Choices) Shows(row int) bool {
	top := w.Scroll().Resolve(w.Len(), w.MaxRows())
	return row >= top && row < top+w.MaxRows()
}

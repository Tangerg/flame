package control

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	SheetFrameColumns = 4
	sheetFrameRows    = 2
	// sheetTitleColumns are the corners, lines and blanks beside a title.
	sheetTitleColumns = 8
)

// Sheet takes the composer's place, down to its key hints. The
// conversation ends above it, so what led to the request stays readable while
// the user decides.
type Sheet struct {
	*base.Dialog
	stack       *Stack
	panel       *kit.Panel
	area, hints image.Rectangle
}

type SheetConfig struct {
	Title string
	// ShortTitle stands in for a title that is wider than the frame.
	ShortTitle func(columns int) string
	// Corner is at the other end of the title's row, if both fit.
	Corner  func() string
	Footer  func(inner image.Point) string
	Content scene.Element
	Hints   func(columns int) ([]Hint, Hint)
	Act     func(keymap.Action)
	// Aim versions the answer that the hints act on, so that a click cannot
	// reach another one that took its place.
	Aim  func() scene.ContentVersion
	Keys func(input.Key) bool
	// Typed takes what the content did not, and above the mouse over what the
	// sheet leaves in view.
	Typed func(input.Event) bool
	Above func(scene.Event) scene.EventResult
	// Scrim dims what is behind the sheet.
	Scrim bool
	Leave func()
}

func (stack *Stack) Sheet(config SheetConfig) *Sheet {
	s := &Sheet{stack: stack}
	theme := stack.Theme
	theme.Subtle = theme.Strong
	s.panel = kit.NewPanel(kit.PanelConfig{
		Scope: theme.Scope(), Content: config.Content, Frame: sheetFrame(0),
		Title: func() string {
			title := s.Title()
			room := max(s.area.Dx()-SheetFrameColumns-2, 0)
			if config.ShortTitle != nil && text.Width(title) > room {
				if short := config.ShortTitle(room); short != "" {
					title = short
				}
			}
			return " " + text.Of(title, theme.Heading).Truncate(room, theme.Glyphs.Ellipsis).String() + " "
		},
		Footer: func() string {
			box := kit.Box{Theme: theme, Frame: s.panel.Frame()}
			return config.Footer(box.InnerRect(s.area.Size()).Size())
		},
	})
	hints := stack.HintRow(func() bool { return s.Foreground() }, config.Hints, config.Act)
	hints.Content = config.Aim
	corner := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		text.Of(config.Corner(), stack.Theme.Muted).Draw(frame.View, 0, 0)
	}})
	body := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: s.panel.Element()}, {Element: corner}, {Element: scene.NewElement(hints)}},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle {
			areas := []image.Rectangle{s.area, {}, s.hints}
			// The title needs the row of the frame first.
			if columns := text.Width(config.Corner()); text.Width(s.Title())+columns+sheetTitleColumns <= s.area.Dx() {
				areas[1] = grid.Area(s.area.Max.X-columns-2, s.area.Min.Y, columns, 1)
			}
			return areas
		},
		Element: scene.ElementConfig{
			Shortcut: OnKey(config.Keys),
			Paint: func(frame scene.Frame) {
				// Whatever the sheet covers goes on below it.
				_, height := frame.Size()
				frame.Fill(image.Rect(s.area.Min.X, s.area.Max.Y, s.area.Max.X, height), grid.Style{})
			},
			Handle: func(event scene.Event) scene.EventResult {
				mouse, ok := event.Input().(input.Mouse)
				switch {
				case !ok:
					return event.Result(config.Typed != nil && config.Typed(event.Input()))
				case mouse.Pos.Y >= s.area.Min.Y:
					return event.Result(false)
				default:
					return config.Above(event)
				}
			},
		},
	})
	dialog := base.DialogConfig{Title: config.Title, Content: body.Element(), CloseRequest: config.Leave}
	if config.Scrim {
		dialog.Backdrop = func(frame scene.Frame) { stack.Theme.Scrim.Over(frame.View) }
	}
	s.Dialog = stack.Page(dialog)
	return s
}

func (s *Sheet) Show() bool {
	s.stack.raise(s)
	return s.Dialog.Show()
}

func sheetFrame(padding int) kit.Frame { return kit.Frame{Padding: layout.Symmetric(padding, 1)} }

// Fit gives the content the space of a sheet, with the gap inside its frame
// only if everything is in view, and returns the rows that the sheet needs.
func (s *Sheet) Fit(space image.Point, gap int, content func(columns, rows int) (complete bool)) int {
	columns, rows := space.X-SheetFrameColumns, space.Y-sheetFrameRows
	if !content(columns, rows-2*gap) {
		gap = 0
		content(columns, rows)
	}
	if frame := sheetFrame(gap); frame.Padding != s.panel.Frame().Padding {
		s.panel.SetFrame(frame)
	}
	return min(space.Y, s.panel.HeightForWidth(space.X))
}

func (s *Sheet) Place(area, hints image.Rectangle) {
	if s.area != area || s.hints != hints {
		s.area, s.hints = area, hints
		s.Element().Invalidate()
	}
}

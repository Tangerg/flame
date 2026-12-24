package terminal

import (
	"fmt"
	"image"
	"slices"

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
	decisionSheetMinRows = 18
	sheetFrameColumns    = 4
	sheetFrameRows       = 2
	// sheetTitleColumns are the corners, lines and blanks beside a title.
	sheetTitleColumns = 8
)

// decisionSheet takes the composer's place, down to its key hints. The
// conversation ends above it, so what led to the request stays readable while
// the user decides.
type decisionSheet struct {
	*base.Dialog
	panel       *kit.Panel
	area, hints image.Rectangle
}

type decisionSheetConfig struct {
	title   string
	content scene.Element
	form    func() *kit.Form
	// keys act on the request before the controls of its form do. hints name
	// them between submitting and leaving.
	keys  func(input.Key) bool
	hints func() []keyHint
	leave func()
}

func (p *interruptPrompts) newDecisionSheet(config decisionSheetConfig) *decisionSheet {
	s := &decisionSheet{}
	s.panel = kit.NewPanel(kit.PanelConfig{
		Scope: p.theme.Scope(), Content: config.content, Frame: sheetFrame(0),
		Title: func() string { return " " + s.Title() + " " },
	})
	hints := newKeyHintRow(p.theme, func() []keyHint {
		submit := keyHint{key: firstKey(p.keys, base.Submit), label: "submit", action: base.Submit}
		leave := keyHint{key: firstKey(base.DefaultDialogKeys(), base.Close), label: p.leaving, action: base.Close}
		return slices.Concat([]keyHint{submit}, config.hints(), []keyHint{leave})
	}, func(action keymap.Action) {
		switch action {
		case base.Submit:
			config.form().Controller().Do(base.Submit)
		case base.Close:
			config.leave()
		default:
			p.act(action)
		}
	})
	order := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		text.Of(p.order(), p.theme.Muted).Draw(frame.View, 0, 0)
	}})
	body := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: s.panel.Element()}, {Element: order}, {Element: hints}},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle {
			areas := []image.Rectangle{s.area, {}, s.hints}
			// The title needs the row of the frame first.
			if columns := text.Width(p.order()); text.Width(s.Title())+columns+sheetTitleColumns <= s.area.Dx() {
				areas[1] = grid.Area(s.area.Max.X-columns-2, s.area.Min.Y, columns, 1)
			}
			return areas
		},
		Element: scene.ElementConfig{
			Shortcut: onKey(config.keys),
			Paint: func(frame scene.Frame) {
				// Whatever the sheet covers goes on below it.
				_, height := frame.Size()
				frame.Fill(image.Rect(s.area.Min.X, s.area.Max.Y, s.area.Max.X, height), grid.Style{})
			},
			Handle: func(event scene.Event) scene.EventResult {
				mouse, ok := event.Input().(input.Mouse)
				if !ok || p.leaveReview != nil || mouse.Pos.Y >= s.area.Min.Y {
					return event.Result(false)
				}
				return scrollFromMargin(event, p.shell.transcript.content)
			},
		},
	})
	dialog := base.DialogConfig{
		Layers: p.stack.Layers, Title: config.title, Content: p.stack.layer(body.Element()), CloseRequest: config.leave,
	}
	if p.leaveReview != nil {
		dialog.Backdrop = func(frame scene.Frame) { p.theme.Scrim.Over(frame.View) }
	}
	s.Dialog = base.NewDialog(dialog)
	return s
}

// order places the open request among those that are decided together.
func (p *interruptPrompts) order() string {
	if p.review == nil || p.review.Reviewing() {
		return ""
	}
	index, total := p.review.Position()
	if total < 2 {
		return ""
	}
	return fmt.Sprintf(" %d of %d ", index, total)
}

func sheetFrame(padding int) kit.Frame { return kit.Frame{Padding: layout.Symmetric(padding, 1)} }

// fitDecision sizes the open request for this terminal and returns the rows it
// covers.
func (p *interruptPrompts) fitDecision(width, height int) int {
	space, below := image.Pt(width, height), hintHeight(width, height)
	if below > 0 {
		below += pageMargin(height)
	}
	if p.leaveReview == nil {
		width = p.shell.bounds(space).Dx()
	}
	// fit reports whether the whole request is in view.
	var sheet *decisionSheet
	var fit func(columns, rows int) bool
	switch {
	case p.approval != nil && p.approvalDialog.Open():
		sheet, fit = p.approvalDialog, p.fitApproval
	case p.questionnaire != nil && p.questionnaire.sheet != nil && p.questionnaire.sheet.Open():
		sheet, fit = p.questionnaire.sheet, p.questionnaire.form.fit
	case p.summary != nil && p.summary.sheet.Open():
		sheet, fit = p.summary.sheet, p.summary.form.fit
	default:
		return 0
	}
	limit := min(height, max(decisionSheetMinRows, height*2/3)) - below
	columns, rows, padding := width-sheetFrameColumns, limit-sheetFrameRows, rowGap(height)
	if !fit(columns, rows-2*padding) {
		padding = 0
		fit(columns, rows)
	}
	if frame := sheetFrame(padding); frame.Padding != sheet.panel.Frame().Padding {
		sheet.panel.SetFrame(frame)
	}
	area := layout.Placement{Anchor: layout.Bottom, Width: width, Height: min(limit, sheet.panel.HeightForWidth(width))}.
		In(image.Pt(space.X, height-below))
	var hints image.Rectangle
	if below > 0 {
		margin := textMargin(width)
		hints = grid.Area(area.Min.X+margin, height-pageMargin(height)-1, width-2*margin, 1)
	}
	if sheet.area != area || sheet.hints != hints {
		sheet.area, sheet.hints = area, hints
		sheet.Element().Invalidate()
	}
	return height - area.Min.Y
}

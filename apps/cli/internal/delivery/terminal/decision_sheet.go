package terminal

import (
	"fmt"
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
	title        string
	shortTitle   func(int) string
	footer       func(image.Point) string
	hiddenAnswer func(int) string
	content      scene.Element
	form         func() *kit.Form
	// keys act on the request before the controls of its form do. hints name
	// them between submitting and leaving.
	keys  func(input.Key) bool
	hints func() []keyHint
	// write takes text that no control of the form did, if the request has a
	// place for it.
	write func(input.Event) bool
	leave func()
}

func (p *interruptPrompts) newDecisionSheet(config decisionSheetConfig) *decisionSheet {
	s := &decisionSheet{}
	frameTheme := p.Theme
	frameTheme.Subtle = p.Theme.Strong
	s.panel = kit.NewPanel(kit.PanelConfig{
		Scope: frameTheme.Scope(), Content: config.content, Frame: sheetFrame(0),
		Title: func() string {
			title := s.Title()
			room := max(s.area.Dx()-sheetFrameColumns-2, 0)
			if config.shortTitle != nil && text.Width(title) > room {
				if short := config.shortTitle(room); short != "" {
					title = short
				}
			}
			label := text.Of(title, frameTheme.Heading).Truncate(room, frameTheme.Glyphs.Ellipsis)
			return " " + label.String() + " "
		},
		Footer: func() string {
			box := kit.Box{Theme: frameTheme, Frame: s.panel.Frame()}
			return config.footer(box.InnerRect(s.area.Size()).Size())
		},
	})
	hints := keyHintRow(p.Theme, func(width int) ([]keyHint, keyHint) {
		submit := keyHint{key: firstKey(p.keys, base.Submit), label: "submit", action: base.Submit}
		if label := config.hiddenAnswer(max(0, width-text.Width(submit.key)-1)); label != "" {
			submit.awaits = true
			submit.label = label
		}
		leave := keyHint{key: firstKey(base.DefaultDialogKeys(), base.Close), action: base.Close, captions: p.leaving}
		return append([]keyHint{submit}, config.hints()...), leave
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
	// The same buttons stay in place when the answer changes or another
	// form opens. Only a click aimed at this answer can act on it.
	hints.Content = func() scene.ContentVersion {
		form := config.form()
		if form == nil {
			return scene.ContentVersion{}
		}
		target := form.Element().Target()
		version := scene.ContentVersion{ID: fmt.Sprintf("%d/%d", target.Node(), target.Generation())}
		for _, field := range form.Controller().Fields() {
			version.Revision += field.Control().Revision()
		}
		return version
	}
	order := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		text.Of(p.order(), p.Theme.Muted).Draw(frame.View, 0, 0)
	}})
	body := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: s.panel.Element()}, {Element: order}, {Element: scene.NewElement(hints)}},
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
				switch {
				case !ok:
					return event.Result(config.write != nil && config.write(event.Input()))
				case p.leaveReview != nil || mouse.Pos.Y >= s.area.Min.Y:
					return event.Result(false)
				default:
					return p.shell.transcript.wheel(event)
				}
			},
		},
	})
	dialog := base.DialogConfig{
		Layers: p.stack.Layers, Title: config.title, Content: p.stack.layer(body.Element()), CloseRequest: config.leave,
	}
	if p.leaveReview != nil {
		dialog.Backdrop = func(frame scene.Frame) { p.Theme.Scrim.Over(frame.View) }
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
	space := image.Pt(width, height)
	if p.leaveReview == nil {
		width = p.shell.bounds(space).Dx()
	}
	// fit reports whether the whole request is in view.
	var sheet *decisionSheet
	var fit func(columns, rows int) bool
	var choices *wordedChoices
	switch {
	case p.approval != nil && p.approvalDialog.Open():
		sheet, fit = p.approvalDialog, p.fitApproval
	case p.questionnaire != nil && p.questionnaire.sheet != nil && p.questionnaire.sheet.Open():
		sheet, fit = p.questionnaire.sheet, p.questionnaire.form.fit
		choices = p.questionnaire.form.choices
	case p.summary != nil && p.summary.sheet.Open():
		sheet, fit = p.summary.sheet, p.summary.form.fit
	default:
		return 0
	}
	p.stack.request = sheet
	limit := min(height, max(decisionSheetMinRows, height*2/3)) - belowComposer(space)
	columns, rows, padding := width-sheetFrameColumns, limit-sheetFrameRows, rowGap(height)
	if !fit(columns, rows-2*padding) {
		padding = 0
		fit(columns, rows)
	}
	if choices != nil {
		choices.reflow(columns)
	}
	if frame := sheetFrame(padding); frame.Padding != sheet.panel.Frame().Padding {
		sheet.panel.SetFrame(frame)
	}
	area, hints := inComposerPlace(space, width, min(limit, sheet.panel.HeightForWidth(width)))
	if sheet.area != area || sheet.hints != hints {
		sheet.area, sheet.hints = area, hints
		sheet.Element().Invalidate()
	}
	return height - area.Min.Y
}

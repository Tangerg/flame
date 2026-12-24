package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	decisionSheetMinRows = 18
	decisionSheetMaxRows = 28
	sheetFrameColumns    = 4
	sheetFrameRows       = 2
)

// decisionSheet takes the composer's place. The conversation ends above it, so
// what led to the request stays readable while the user decides.
type decisionSheet struct {
	*base.Dialog
	panel *kit.Panel
	area  image.Rectangle
}

type decisionSheetConfig struct {
	title   string
	content scene.Element
	// keys act on the request before the controls of its form do.
	keys  func(input.Key) bool
	leave func()
}

func (p *interruptPrompts) newDecisionSheet(config decisionSheetConfig) *decisionSheet {
	s := &decisionSheet{}
	s.panel = kit.NewPanel(kit.PanelConfig{
		Scope: p.theme.Scope(), Content: config.content, Frame: kit.Frame{Padding: layout.Symmetric(0, 1)},
		Title: func() string { return s.Title() },
	})
	body := scene.NewGroup(scene.GroupConfig{
		Items:  []scene.Item{{Element: s.panel.Element()}},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle { return []image.Rectangle{s.area} },
		Element: scene.ElementConfig{
			Shortcut: onKey(config.keys),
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

// fitDecision sizes the open request for this terminal and returns the rows it
// covers.
func (p *interruptPrompts) fitDecision(width, height int) int {
	space, limit := image.Pt(width, height), min(height, max(decisionSheetMinRows, height*2/3), decisionSheetMaxRows)
	if p.leaveReview == nil {
		width = p.shell.bounds(space).Dx()
	}
	columns, rows := width-sheetFrameColumns, limit-sheetFrameRows
	var sheet *decisionSheet
	switch {
	case p.approval != nil && p.approvalDialog.Open():
		sheet = p.approvalDialog
		p.fitApproval(columns, rows)
	case p.questionnaire != nil && p.questionnaire.sheet != nil && p.questionnaire.sheet.Open():
		sheet = p.questionnaire.sheet
		p.questionnaire.form.fit(columns, rows)
	case p.summary != nil && p.summary.sheet.Open():
		sheet = p.summary.sheet
		p.summary.form.fit(columns, rows)
	default:
		return 0
	}
	area := layout.Placement{Anchor: layout.Bottom, Width: width, Height: min(limit, sheet.panel.HeightForWidth(width))}.In(space)
	if sheet.area != area {
		sheet.area = area
		sheet.Element().Invalidate()
	}
	return area.Dy()
}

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
	frame *kit.Dialog
}

func (p *interruptPrompts) newDecisionSheet(behavior base.DialogConfig) decisionSheet {
	theme := p.theme
	if p.leaveReview == nil {
		theme.Scrim = kit.Scrim{}
		answer := behavior.Preview
		behavior.Preview = func(event scene.Event) scene.EventResult {
			if mouse, ok := event.Input().(input.Mouse); ok && mouse.Pos.Y < p.sheetTop {
				return scrollFromMargin(event, p.shell.transcript.content)
			}
			return answer(event)
		}
	}
	frame := p.stack.mount(kit.DialogConfig{
		Behavior: behavior, Scope: theme.Scope(), Glyphs: p.glyphs,
		Where: layout.Placement{Anchor: layout.Bottom, Height: decisionSheetMaxRows}, Fit: true,
	})
	return decisionSheet{Dialog: frame.Controller(), frame: frame}
}

// fitDecision sizes the open request for this terminal and returns the rows it
// covers.
func (p *interruptPrompts) fitDecision(width, height int) int {
	limit := min(height, max(decisionSheetMinRows, height*2/3), decisionSheetMaxRows)
	if p.leaveReview == nil {
		width = p.shell.bounds(image.Pt(width, height)).Dx()
	}
	columns, rows := width-sheetFrameColumns, limit-sheetFrameRows
	var sheet decisionSheet
	switch {
	case p.approval != nil && p.approvalDialog.Open():
		sheet = p.approvalDialog
		p.fitApproval(columns, rows)
	case p.questionnaire != nil && p.questionnaire.sheet.Dialog != nil && p.questionnaire.sheet.Open():
		sheet = p.questionnaire.sheet
		p.questionnaire.form.fit(columns, rows)
	case p.summary != nil && p.summary.sheet.Open():
		sheet = p.summary.sheet
		p.summary.form.fit(columns, rows)
	default:
		return 0
	}
	sheet.frame.SetWhere(layout.Placement{Anchor: layout.Bottom, Width: width, Height: limit})
	covered := min(limit, sheet.frame.Panel().HeightForWidth(width))
	p.sheetTop = height - covered
	return covered
}

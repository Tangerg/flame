package terminal

import (
	"fmt"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const decisionSheetMinRows = 18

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
	hints func() []control.Hint
	// write takes text that no control of the form did, if the request has a
	// place for it.
	write func(input.Event) bool
	leave func()
}

func (p *interruptPrompts) newDecisionSheet(config decisionSheetConfig) *control.Sheet {
	return p.stack.Sheet(control.SheetConfig{
		Title: config.title, ShortTitle: config.shortTitle, Corner: p.order, Footer: config.footer, Content: config.content,
		Hints: func(width int) ([]control.Hint, control.Hint) {
			submit := control.Hint{Key: control.FirstKey(p.keys, base.Submit), Label: "submit", Action: base.Submit}
			if label := config.hiddenAnswer(max(0, width-text.Width(submit.Key)-1)); label != "" {
				submit.Awaits = true
				submit.Label = label
			}
			leave := control.Hint{Key: control.FirstKey(base.DefaultDialogKeys(), base.Close), Action: base.Close, Captions: p.leaving}
			return append([]control.Hint{submit}, config.hints()...), leave
		},
		Act: func(action keymap.Action) {
			switch action {
			case base.Submit:
				config.form().Controller().Do(base.Submit)
			case base.Close:
				config.leave()
			default:
				p.act(action)
			}
		},
		Aim: func() scene.ContentVersion {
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
		},
		Keys: config.keys, Typed: config.write,
		Above: func(event scene.Event) scene.EventResult {
			if p.leaveReview != nil {
				return event.Result(false)
			}
			return p.shell.transcript.wheel(event)
		},
		Scrim: p.leaveReview != nil, Leave: config.leave,
	})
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

// fitDecision sizes the open request for this terminal and returns the rows it
// covers.
func (p *interruptPrompts) fitDecision(width, height int) int {
	space := image.Pt(width, height)
	if p.leaveReview == nil {
		width = p.shell.bounds(space).Dx()
	}
	var sheet *control.Sheet
	var fit func(columns, rows int) (complete bool)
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
	limit := min(height, max(decisionSheetMinRows, height*2/3)) - belowComposer(space)
	rows := sheet.Fit(image.Pt(width, limit), control.RowGap(height), fit)
	if form := p.questionnaire; form != nil && sheet == form.sheet && form.form.choices != nil {
		form.form.choices.Reflow(width - control.SheetFrameColumns)
	}
	area, hints := inComposerPlace(space, width, rows)
	sheet.Place(area, hints)
	return height - area.Min.Y
}

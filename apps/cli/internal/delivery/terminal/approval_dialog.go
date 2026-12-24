package terminal

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	approvalDetailMaxRows = 4
	compactApprovalRows   = 4
	approvalPreviewRows   = 6
	// previewFooterRows separates the choices and tells how much is out of view.
	previewFooterRows = 1
)

type approvalPane struct {
	theme    kit.Theme
	title    string
	risk     text.Line
	summary  text.Line
	detail   *kit.Paragraph
	body     kit.Stack
	preview  approvalPreview
	view     *kit.Transcript
	group    *scene.Group
	heading  scene.Element
	shortcut scene.Snapshot[approvalShortcut]
	form     *kit.Form
	choice   *approvalChoices
	reason   *base.Editor
	edited   bool
	merged   bool
	scrolls  bool
	gap      int
	inspect  func()
	notify   func(string)
	leave    func()
}

type approvalShortcut struct {
	approvalOffer
	area image.Rectangle
}

type approvalOffer struct {
	field  *approvalChoices
	action approvalAction
}

func (action approvalAction) answer(reason string, override *conversation.ToolArgumentOverride) conversation.ApprovalAnswer {
	decision := conversation.ApprovalAnswer{Decision: action.decision, Remember: action.remember}
	if decision.Decision == protocol.DecisionDeny {
		decision.Reason = strings.TrimSpace(reason)
	} else {
		decision.ArgumentOverride = override
	}
	return decision
}

func (a *approvalPane) initialize() {
	a.heading = scene.NewElement(scene.ElementConfig{Paint: a.drawHeading, Handle: a.clickDecision})
	a.group = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Element: scene.ElementConfig{
		Measure: layout.MeasureRows(func(width int) int {
			if a.form == nil {
				return 0
			}
			return a.headingRows(width) + a.gap + a.body.HeightForWidth(width) + previewFooterRows + a.form.HeightForWidth(width)
		}),
	}, Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
		formRows := 0
		if a.form != nil {
			formRows = min(a.form.Element().Measure(layout.Down, space.X), max(space.Y-1, 0))
		}
		available := max(space.Y-formRows, 1)
		// Keep the risk and the command together if only one row fits.
		a.merged = available == 1
		headRows := a.headingRows(space.X)
		if headRows+min(a.body.HeightForWidth(space.X), approvalPreviewRows) > available {
			headRows = 1
		}
		slots := []layout.Slot{{Size: layout.Fixed(headRows)}, {Size: layout.Flex(1)}}
		if a.form != nil {
			slots = append(slots, layout.Slot{Size: layout.Fixed(formRows)})
		}
		areas := (layout.Flow{Axis: layout.Down}).Rects(space.Point, slots)
		areas[1].Min.Y += min(a.gap, areas[1].Dy())
		a.scrolls = a.body.HeightForWidth(space.X) > max(areas[1].Dy()-previewFooterRows, 1)
		return areas
	}})
	a.replacePreview(nil)
}

func (a *approvalPane) Element() scene.Element { return a.group.Element() }

func (a *approvalPane) setForm(form *kit.Form, choice *approvalChoices, reason *base.Editor, leave func()) {
	a.form, a.choice, a.reason, a.leave = form, choice, reason, leave
	a.compose()
}

func (a *approvalPane) compose() {
	items := []scene.Item{{Element: a.heading}, {Element: a.view.Element(), Paint: a.drawPreview}}
	if a.form != nil {
		items = append(items, scene.Item{Element: a.form.Element()})
	}
	if err := a.group.Set(items...); err != nil {
		panic(err)
	}
}

func (a *approvalPane) replacePreview(blocks kit.Stack) {
	if a.view != nil {
		a.view.Controller().Close()
	}
	a.body = blocks
	a.view = kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{
			Key: "approval-preview", MaxItems: 1,
			Gesture: func(gesture base.TranscriptGesture) {
				if gesture.Kind == base.TranscriptClick {
					a.inspect()
				}
			},
		},
		Scope: a.theme.Scope(),
	})
	a.view.Element().SetFocusable(func() bool { return false })
	a.view.Controller().Scroll().ToTop()
	if len(blocks) > 0 {
		if _, err := a.view.Controller().Add(blocks); err != nil {
			panic(err)
		}
	}
	a.compose()
}

// verdict names the decision in force once it has scrolled away. The link leads
// to the opposite decision when that is out of view.
func (a *approvalPane) verdict(width int) (decision, link text.Line, opposite approvalAction) {
	if a.choice != nil && !a.choice.rows.shows(a.choice.Selected()) {
		decision = a.decision()
	}
	opposite, link = a.oppositeOnce()
	room := max(width-a.risk.Width()-choiceGap, 0)
	decision = decision.Truncate(room, a.theme.Glyphs.Ellipsis)
	if len(decision) != 0 && len(link) != 0 {
		room -= choiceGap
	}
	if a.merged || decision.Width()+link.Width() > room {
		link = nil
	}
	return decision, link, opposite
}

func (a *approvalPane) verdictWidth(width int) int {
	decision, link, _ := a.verdict(width)
	used := 0
	for _, line := range []text.Line{decision, link} {
		if len(line) != 0 {
			used += line.Width() + choiceGap
		}
	}
	return used
}

func (a *approvalPane) headingRows(width int) int {
	return min(a.detail.HeightForWidth(max(width-a.verdictWidth(width), 1)), approvalDetailMaxRows)
}

func (a *approvalPane) drawHeading(frame scene.Frame) {
	width, height := frame.Size()
	decision, link, opposite := a.verdict(width)
	left := max(width-a.verdictWidth(width), 0)
	var shortcut approvalShortcut
	x := width
	if len(link) != 0 {
		x -= link.Width()
		shortcut = approvalShortcut{approvalOffer{a.choice, opposite}, grid.Area(x, 0, link.Width(), 1)}
		link.Draw(frame.View, x, 0)
		x -= choiceGap
	}
	a.shortcut.Stage(frame, shortcut)
	decision.Draw(frame.View, x-decision.Width(), 0)

	column := frame.View.Sub(grid.Area(0, 0, left, height))
	if height == a.headingRows(width) && !a.merged {
		a.detail.Draw(column)
		return
	}
	summary := a.summary
	if a.merged && a.previewCommand() != "" {
		summary = text.Of(a.previewCommand(), a.theme.Strong)
	}
	append(a.risk.Clone(), summary...).Truncate(left, a.theme.Glyphs.Ellipsis).Draw(column, 0, 0)
}

func (a *approvalPane) oppositeOnce() (approvalAction, text.Line) {
	if a.choice == nil {
		return approvalAction{}, nil
	}
	chosen := a.choice.action()
	if chosen.decision == "" {
		return approvalAction{}, nil
	}
	for i := range a.choice.Len() {
		other, _ := a.choice.At(i)
		if other.decision != "" && other.decision != chosen.decision && other.remember == "" {
			if a.choice.rows.shows(i) {
				return approvalAction{}, nil
			}
			label := strings.ToLower(other.heading(a.theme, a.edited).String())
			return other, text.Of(fmt.Sprintf("[%d %s]", i+1, label), a.theme.Accent)
		}
	}
	return approvalAction{}, nil
}

func (a *approvalPane) clickDecision(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	offer, _ := event.Read(&a.shortcut, func(shown approvalShortcut) approvalOffer {
		if !mouse.Pos.In(shown.area) {
			return approvalOffer{}
		}
		return shown.approvalOffer
	})
	if offer.field == nil {
		return event.Result(false)
	}
	if offer.field != a.choice {
		return event.Result(true)
	}
	if err := a.choice.Element().RequestFocusFirst(); err != nil {
		a.notify("could not focus the approval decision: " + err.Error())
		return event.Result(true)
	}
	a.choice.choose(offer.action)
	return event.Result(true)
}

func (a *approvalPane) decision() text.Line {
	if a.choice == nil {
		return nil
	}
	return a.choice.action().heading(a.theme, a.edited)
}

func (action approvalAction) heading(theme kit.Theme, edited bool) text.Line {
	style := theme.Success
	switch action.decision {
	case protocol.DecisionAllow:
	case protocol.DecisionDeny:
		style = theme.Danger
	default:
		style = theme.Accent
	}
	verdict, scope := action.label(edited)
	return append(text.Of(verdict, style), text.Of(scope, theme.Warning)...)
}

func (a *approvalPane) previewCommand() string {
	if a.edited && a.choice != nil && a.choice.action().decision == protocol.DecisionAllow {
		return a.preview.replacement
	}
	return a.preview.command
}

func (a *approvalPane) drawPreview(frame scene.Frame) {
	width, height := frame.Size()
	rows := height
	if height > 1 {
		rows -= previewFooterRows
	}
	window := a.view.Draw(frame.Sub(grid.Area(0, 0, width, rows)))
	// With one row, the section title alone would let the tool's description
	// stand in for the command. Keep the same scroll and inspection target.
	if command := a.previewCommand(); rows == 1 && command != "" && window.BodyFrom == window.Content.StartRow() {
		row := frame.View.Sub(grid.Area(0, 0, width, 1))
		row.Fill(row.Bounds(), a.theme.Surface)
		kit.Label{Text: command, Style: a.theme.Strong, Ellipsis: a.theme.Glyphs.Ellipsis}.Draw(row)
	}
	if height <= 1 {
		return
	}
	footer := frame.View.Sub(grid.Area(0, rows, width, 1))
	total := window.Content.Height()
	if total > rows {
		text.Of(a.theme.Glyphs.Rule, a.theme.Divider).Tile(footer, 0)
	}
	var original, position text.Line
	if a.edited && a.choice != nil && a.choice.action().decision == protocol.DecisionDeny && a.preview.command != "" && rows > 1 && total > rows {
		// The comparison starts with the replacement, but a denial applies to the original.
		original = text.Of(a.preview.command+" ", a.theme.Strong)
	}
	if total > rows {
		start := window.BodyFrom - window.Content.StartRow()
		position = text.Of(fmt.Sprintf(" %d–%d/%d", start+1, min(start+rows, total), total), a.theme.Muted)
	}
	kit.Split{Start: original, End: position, Ellipsis: a.theme.Glyphs.Ellipsis}.Draw(footer)
}

// fitApproval keeps the risk, the request and a few choices in view at any
// size. Blank rows and further choices follow once the request itself has room.
func (p *interruptPrompts) fitApproval(width, limit int) (complete bool) {
	const headingRows = 1
	a := &p.approvalPane
	request, choices := a.body.HeightForWidth(width), a.choice.Len()
	spare := limit - headingRows - (a.form.HeightForWidth(width) - a.choice.rows.HeightForWidth(width))
	complete = spare >= request+choices+previewFooterRows+1
	a.gap = 0
	switch preview := min(request, approvalPreviewRows); {
	case spare >= preview+choices+previewFooterRows+1:
		a.gap = 1
	case spare < preview+choices:
		choices = min(spare, compactApprovalRows)
	}
	a.choice.rows.fit(choices)
	return complete
}

func (p *interruptPrompts) setApprovalForm(initial approvalAction, feedback string) {
	review, approval := p.review, p.approval
	p.approvalPane.edited = p.approvalOverride != nil
	scope := initial.remember
	if scope == "" {
		scope = protocol.ApprovalRuleScope(p.remember())
	}
	reason := base.NewEditor(base.EditorConfig{
		SingleLine: true, Initial: feedback, Placeholder: "Feedback (optional)", Clipboard: p.clipboard, Look: p.theme,
	})
	choice := newApprovalChoices(&p.approvalPane, approval, initial, scope, reason)
	form := kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []*base.Field{base.NewField(base.FieldConfig{Control: choice.rows})},
			Keys:   p.keys,
			Submit: func(id base.SubmissionID) (scene.ActionState, error) {
				if p.review != review || p.approval != approval || p.approvalPane.reason != reason {
					return scene.Unchanged, scene.ErrStale
				}
				return p.answerApproval(choice.action(), id)
			},
		},
		Scope: p.theme.Scope(),
	})
	p.approvalPane.setForm(form, choice, reason, func() {
		if !p.backInterrupt() {
			p.park(p.approvalDialog.Dialog)
		}
	})
}

func approvalRisk(level protocol.RiskLevel) string {
	name := string(level)
	return strings.ToUpper(name[:min(1, len(name))]) + name[min(1, len(name)):] + " risk"
}

func approvalReasons(reasons []string) string {
	labels := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		switch reason {
		case "hook":
			reason = "a hook asked for review"
		case "workspaceCommand":
			reason = "runs in the workspace"
		case "workspaceWrite":
			reason = "writes to the workspace"
		case "networkAccess":
			reason = "uses the network"
		case "externalTool":
			reason = "external tool"
		case "outsideWorkspace":
			reason = "reaches outside the workspace"
		case "unknownMutation":
			reason = "unknown effects"
		case "catastrophicCommand":
			reason = "likely to cause serious damage"
		case "scriptTools":
			reason = "can call other tools"
		}
		labels = append(labels, reason)
	}
	return strings.Join(labels, ", ")
}

func (p *interruptPrompts) prepareApproval(approval conversation.Approval, previous conversation.Answer) {
	p.approval = &approval
	var feedback string
	p.approvalOverride = nil
	initial := p.defaultApprovalAction()
	if answer, ok := previous.(conversation.ApprovalAnswer); ok {
		initial = approvalAction{answer.Decision, answer.Remember}
		feedback = answer.Reason
		p.approvalOverride = answer.ArgumentOverride
	}
	p.setApprovalForm(initial, feedback)
	p.approvalPane.title = p.runs().requestTitle(approval, p.theme.Glyphs)
	riskStyle := p.theme.Subtle
	switch approval.Risk {
	case protocol.RiskMedium:
		riskStyle = p.theme.Warning
	case protocol.RiskHigh, protocol.RiskCritical:
		riskStyle = p.theme.Danger
	}
	p.approvalPane.risk = text.Of(approvalRisk(approval.Risk)+"  ", riskStyle)
	p.approvalPane.summary = text.Of(approvalReasons(approval.Reasons), p.theme.Text)
	detail := []text.Line{append(p.approvalPane.risk.Clone(), p.approvalPane.summary...)}
	if problem := p.review.SubmissionFailure(); problem != "" {
		p.approvalPane.summary = text.Of(statusLineText(problem), p.theme.Danger)
		detail = append(detail, p.approvalPane.summary)
	}
	p.approvalPane.detail.SetText(detail)
	p.setApprovalPreview()
	p.approvalDialog.SetTitle(statusLineText(p.approvalPane.title))
}

func (p *interruptPrompts) approvalSummary() string {
	var problem string
	if err := p.approvalPane.form.Controller().Error(); err != nil {
		problem = err.Error()
		if errors.Is(err, protocol.ErrEditForbidden) {
			problem += "\nEditable values · " + statusLineText(strings.Join(p.approval.EditablePaths, ", "))
		}
	}
	return strings.Join(nonEmptyStrings([]string{
		problem, p.review.SubmissionFailure(), approvalReasons(p.approval.Reasons),
	}), "\n")
}

func (p *interruptPrompts) setApprovalPreview() {
	pane := &p.approvalPane
	pane.preview = p.approvalPreview()
	presentation := blockPresentation{terminalAppearance: p.terminalAppearance}
	var blocks kit.Stack
	for _, section := range pane.preview.shown {
		if section.Language == codeLanguageBash {
			// Leave the full request intact for the details reader.
			section.Text = shellPreviewText(section.Text)
		}
		if section.Title == "" && section.Style == toolSectionParagraph {
			blocks = append(blocks, kit.NewParagraph(section.Text, pane.theme.Muted))
			continue
		}
		content := renderToolSections(presentation, []toolSection{section}, fullToolDetail)
		if len(content) == 0 {
			continue
		}
		if len(blocks) > 0 {
			blocks = append(blocks, kit.Gap(1))
		}
		if section.Title != "" {
			style := pane.theme.Muted
			if section.Style == toolSectionChange {
				style = pane.theme.Text
			}
			blocks = append(blocks, section.heading(pane.theme, style))
		}
		blocks = append(blocks, content...)
	}
	if len(blocks) == 0 {
		blocks = append(blocks, kit.NewParagraph("This request has no additional preview.", pane.theme.Text))
	}
	pane.replacePreview(blocks)
}

func (p *interruptPrompts) answerApproval(action approvalAction, id base.SubmissionID) (scene.ActionState, error) {
	if action == (approvalAction{}) {
		p.openApprovalArgumentEditor()
		return scene.Applied, nil
	}
	answer := action.answer(p.approvalPane.reason.Text(), p.approvalOverride)
	if answer.ArgumentOverride == nil && answer.Remember == "" {
		p.acceptAnswer(answer)
		return scene.Applied, nil
	}
	if !p.preview(p, answer, id) {
		return scene.Unchanged, approvalPreviewOperation.busy()
	}
	return scene.Started, nil
}

func (p *interruptPrompts) closeApproval() {
	p.approval = nil
	p.approvalOverride = nil
	p.dismissApprovalEditor()
	p.approvalPane.setForm(nil, nil, nil, nil)
	p.approvalDialog.Dismiss()
}

func nonEmptyStrings(values []string) []string {
	out := values[:0]
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			out = append(out, value)
		}
	}
	return out
}

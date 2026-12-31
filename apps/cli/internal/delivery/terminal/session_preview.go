package terminal

import (
	"context"
	"fmt"
	"image"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const sessionPreviewRows = 9

// sessionPreview holds what a session last did, in the look of the
// conversation it came from.
type sessionPreview struct {
	view      conversation.View
	stats     string
	requests  []requestPreview
	attention []grid.Drawable
	prompt    *userMessageBlock
	activity  []grid.Drawable
}

type requestPreview struct {
	heading       kit.Split
	actionWidth   int
	tool, command text.Line
}

func previewSession(snapshot conversation.View, unsent authoring.Message, presentation blockPresentation) (*sessionPreview, error) {
	theme := presentation.Theme
	preview := &sessionPreview{view: snapshot}
	add := func(value string, style grid.Style) { preview.attend(theme, value, style) }
	history := indexRuns(snapshot.Items.Runs)
	for _, interrupt := range snapshot.Interrupts {
		title := history.requestTitle(interrupt, theme.Glyphs)
		request := requestPreview{heading: kit.Split{
			Start: text.Of(reading.OneLine(title), theme.Warning),
			Gap:   2, Ellipsis: theme.Glyphs.Ellipsis,
		}}
		if approval, ok := interrupt.(conversation.Approval); ok {
			request.heading.End = text.Of(approvalRisk(approval.Risk), theme.Warning)
			request.actionWidth = text.Width(reading.OneLine(approval.Heading()))
			request.tool = text.Of(reading.OneLine(approval.Tool.Name), theme.Warning)
			request.command = text.Of(text.Printable(text.SingleLine(toolLabel(*approval.Tool))), theme.Text)
		}
		preview.requests = append(preview.requests, request)
	}
	if goal := snapshot.Info.Current.Goal; goal != nil {
		add("Goal · "+string(goal.Status)+" · "+goal.Objective, theme.Accent)
		if reason := goal.Reason; reason != nil && reason.Code != goalworkflow.GoalReasonStoppedByUser {
			add(goalReason(*reason), theme.Text)
		}
	}
	latest, ok := snapshot.LatestRun()
	switch {
	case !unsent.IsEmpty():
		draft := "Draft"
		if unsent.HasTextInput() {
			draft += format.Separator + unsent.Text
		}
		for _, file := range unsent.Attachments {
			draft += format.Separator + "@" + file.Name
		}
		add(draft, theme.Text)
	case !ok:
		add("No runs yet", theme.Muted)
	}
	if !ok {
		return preview, nil
	}
	var children, active int
	for _, run := range snapshot.Items.Runs {
		if run.ParentRunID != "" && run.RootRunID == latest.ID {
			children++
			if run.Status != protocol.RunStatusFinished {
				active++
			}
		}
	}
	usage := latest.Usage
	if usage.Calls > 0 {
		preview.stats = control.JoinLabels(countedNoun(int(usage.Calls), "model call"), compactUsageLabel(usage, presentation.Theme.Glyphs))
	}
	if children > 0 {
		add(fmt.Sprintf("%d/%d subagents active", active, children), theme.Muted)
	}
	if outcomeWarning(conversation.OutcomeOf(latest)) != "" {
		preview.attention = append(preview.attention, newOutcomeBlock(presentation, history[latest.ID]))
	}
	var activity *conversation.Block
	for _, block := range slices.Backward(conversation.Readable(snapshot.Transcript())) {
		if block.RunID != latest.ID {
			continue
		}
		if block.Kind == conversation.BlockUser {
			preview.prompt = newPromptExcerpt(theme, promptName(block))
			break
		}
		if activity != nil {
			continue
		}
		switch block.Kind {
		case conversation.BlockAssistant, conversation.BlockNotice, conversation.BlockQuestion, conversation.BlockTool:
			activity = &block
		}
	}
	if activity == nil {
		return preview, nil
	}
	var awaiting string
	if activity.Tool != nil {
		key := conversation.BlockKey(activity.RunID, activity.ID)
		awaiting = awaitedFromUser(snapshot.Interrupts, activity.RunID, key, *activity.Tool)
		if awaiting == awaitingApproval {
			// The command belongs beside its approval even when a different tool is latest.
			return preview, nil
		}
	}
	shown, err := presentation.present(*activity)
	if err != nil {
		return nil, err
	}
	if tool, ok := shown[0].(*toolBlock); ok {
		tool.rows[0].awaiting = awaiting
		tool.refresh(&tool.rows[0])
	}
	preview.activity = shown
	return preview, nil
}

func (p *sessionPreview) attend(theme kit.Theme, value string, style grid.Style) {
	notice := kit.NewParagraph(reading.OneLine(value), style)
	notice.MaxRows, notice.Ellipsis = control.NoticeRows, theme.Glyphs.Ellipsis
	p.attention = append(p.attention, notice)
}

func (b *sessionBrowser) refreshPreview() {
	if b.dialog == nil || !b.dialog.Open() {
		return
	}
	pane := b.pane
	row, ok := pane.picker.List().Current()
	if ok && row.card == nil {
		return
	}
	selected, ok := chosenSession(row, ok)
	changed := pane.previewID != selected.ID
	if changed {
		pane.previewID, pane.preview, pane.previewFailed = selected.ID, nil, nil
	}
	if pane.dashboard != nil {
		pane.selectAgent(selected, changed)
	}
	if !ok {
		b.tasks.operations.Cancel(sessionPreviewOperation)
		return
	}
	if selected.ID == b.session.Info.ID {
		b.tasks.operations.Cancel(sessionPreviewOperation)
		b.presentPreview(b.session.View, nil)
		return
	}
	b.tasks.application(sessionPreviewOperation, func(ctx context.Context) (conversation.View, error) {
		return b.runtime.GetSession(ctx, selected.ID)
	}, b.presentPreview)
}

func (b *sessionBrowser) presentPreview(view conversation.View, err error) {
	pane := b.pane
	pane.preview = nil
	if err == nil {
		pane.preview, err = previewSession(view, b.unsent(view.Info.ID), b.presentation())
	}
	pane.previewFailed = err
	pane.picker.Element().Invalidate()
	if pane.group != nil {
		pane.group.Element().Invalidate()
	}
	b.finishOpeningReview()
}

// facts come behind what the session did. Its row has its state.
func (s *sessionCenterPane) facts(session conversation.Card) string {
	if s.preview == nil {
		return session.DefaultModel().Model
	}
	return control.JoinLabels(session.DefaultModel().Model, s.preview.stats)
}

func (s *sessionCenterPane) previewLine(value string, style grid.Style) kit.Split {
	return kit.Split{Start: text.Of(value, style), Ellipsis: s.theme.Glyphs.Ellipsis}
}

// activity is what the current session last did. gap sets its parts apart.
func (s *sessionCenterPane) activity(gap kit.Gap, space image.Point) kit.Stack {
	if s.previewFailed != nil {
		return kit.Stack{control.NewWarning("could not load the preview: "+s.previewFailed.Error()).Paragraph(s.theme, "", s.theme.Text)}
	}
	if s.preview == nil {
		return nil
	}
	var rows kit.Stack
	add := func(part ...grid.Drawable) {
		if len(rows) > 0 {
			rows = append(rows, gap)
		}
		rows = append(rows, part...)
	}
	// A command must not push the next decision off a short screen.
	extra := space.Y - len(s.preview.requests)
	for _, request := range s.preview.requests {
		heading := request.heading
		if space.X < request.actionWidth+heading.Gap+heading.End.Width() && request.tool.Width() < request.actionWidth {
			heading.Start = request.tool
		}
		rows = append(rows, heading)
		if extra > 0 && len(request.command) > 0 {
			rows = append(rows, kit.Split{Start: request.command, Ellipsis: s.theme.Glyphs.Ellipsis})
			extra--
		}
	}
	if len(s.preview.attention) > 0 {
		add(s.preview.attention...)
	}
	if prompt := s.preview.prompt; prompt != nil {
		// Leave a row for what came of the prompt even on a short screen.
		end := rows.HeightForWidth(space.X) + prompt.HeightForWidth(space.X)
		if len(rows) > 0 {
			end += int(gap)
		}
		if len(s.preview.activity) == 0 || end+int(gap) < space.Y {
			add(prompt)
		}
	}
	if len(s.preview.activity) > 0 {
		add(s.preview.activity...)
	}
	return rows
}

// caption is the preview below a list, whose row already has the title.
func (s *sessionCenterPane) caption(session conversation.Card, width int) kit.Stack {
	inset := control.PreviewInset(s.theme.Glyphs)
	facts := s.facts(session)
	place := fitWorkspace(session.Workspace, max(width-inset-text.Width(facts)-control.ColumnGap, 0), s.theme.Glyphs.Ellipsis)
	rows := append(kit.Stack{s.previewLine(control.JoinLabels(facts, place), s.theme.Subtle)}, s.activity(0, image.Pt(width-inset, sessionPreviewRows-1))...)
	return kit.Stack{kit.Indent{Body: rows, Left: inset}}
}

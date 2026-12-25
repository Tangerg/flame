package terminal

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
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
	stats     string
	attention []grid.Drawable
	prompt    *userMessageBlock
	activity  []grid.Drawable
}

func previewSession(snapshot conversation.SessionSnapshot, unsent authoring.Message, presentation blockPresentation) (*sessionPreview, error) {
	theme := presentation.theme
	preview := &sessionPreview{}
	add := func(value string, style grid.Style) { preview.attend(theme, value, style) }
	history := newTranscriptHistory()
	history.ReplaceRuns(snapshot.Runs)
	for _, interrupt := range snapshot.Interrupts {
		add(history.requestTitle(interrupt, presentation.theme.Glyphs), theme.Warning)
	}
	if goal := snapshot.Goal; goal != nil {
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
	for _, run := range snapshot.Runs {
		if !run.Lineage.IsRoot() && run.Lineage.RootRunID() == latest.ID {
			children++
			if run.Status != protocol.RunStatusFinished {
				active++
			}
		}
	}
	if work := latest.Work; work != nil {
		preview.stats = joinStatusLabels(countedNoun(int(work.Usage.Calls), "model call"), compactUsageLabel(work.Usage, presentation.theme.Glyphs))
	}
	if children > 0 {
		add(fmt.Sprintf("%d/%d subagents active", active, children), theme.Muted)
	}
	if outcomeWarning(latest.Outcome) != "" {
		preview.attention = append(preview.attention, newOutcomeBlock(presentation, latest))
	}
	for _, block := range slices.Backward(conversation.Readable(snapshot.Transcript)) {
		if block.RunID != latest.ID {
			continue
		}
		if block.Kind == conversation.BlockUser {
			preview.prompt = newPromptExcerpt(theme, promptName(block))
			break
		}
		if preview.activity != nil {
			continue
		}
		switch block.Kind {
		case conversation.BlockAssistant, conversation.BlockNotice, conversation.BlockQuestion, conversation.BlockTool:
			var err error
			if preview.activity, err = presentation.present(block); err != nil {
				return nil, err
			}
			if tool, ok := preview.activity[0].(*toolBlock); ok {
				key := conversation.BlockKey(block.RunID, block.ID)
				tool.rows[0].awaiting = awaitedFromUser(snapshot.Interrupts, block.RunID, key, *block.Tool)
				tool.refresh(&tool.rows[0])
			}
		}
	}
	return preview, nil
}

func (p *sessionPreview) attend(theme kit.Theme, value string, style grid.Style) {
	notice := kit.NewParagraph(statusLineText(value), style)
	notice.MaxRows, notice.Ellipsis = noticeMaxRows, theme.Glyphs.Ellipsis
	p.attention = append(p.attention, notice)
}

func (b *sessionBrowser) refreshPreview() {
	if b.dialog == nil || !b.dialog.Open() {
		return
	}
	pane := b.pane
	selected, ok := pane.picker.List().Current()
	if ok && selected.ID == "" {
		return
	}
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
	b.loadPreview(selected.ID)
}

func (b *sessionBrowser) loadPreview(sessionID string) {
	pane := b.pane
	b.tasks.application(sessionPreviewOperation, func(ctx context.Context) (conversation.SessionSnapshot, error) {
		return b.runtime.GetSession(ctx, sessionID)
	}, func(snapshot conversation.SessionSnapshot, err error) {
		if d := pane.dashboard; d != nil {
			d.activeRunID = ""
			d.waiting = nil
			if err == nil {
				if run, ok := snapshot.ActiveRun(); ok {
					d.activeRunID = run.ID
					d.waiting = snapshot.Interrupts
					d.waitingRuns.ReplaceRuns(snapshot.Runs)
				}
			}
		}
		if err == nil {
			pane.preview, err = previewSession(snapshot, b.unsent(sessionID), b.presentation())
		}
		pane.previewFailed = err
		if err != nil {
			pane.preview = nil
		}
		pane.picker.Element().Invalidate()
		if pane.group != nil {
			pane.group.Element().Invalidate()
		}
	})
}

// facts come behind what the session did. Its row has its state.
func (s *sessionCenterPane) facts(session conversation.Session) string {
	if s.preview == nil {
		return session.Model
	}
	return joinStatusLabels(session.Model, s.preview.stats)
}

func (s *sessionCenterPane) previewLine(value string, style grid.Style) kit.Split {
	return kit.Split{Start: text.Of(value, style), Ellipsis: s.theme.Glyphs.Ellipsis}
}

// activity is what the current session last did. gap sets its parts apart.
func (s *sessionCenterPane) activity(gap kit.Gap) kit.Stack {
	if s.previewFailed != nil {
		return kit.Stack{newWarning("could not load the preview: "+s.previewFailed.Error()).paragraph(s.theme, "", s.theme.Text)}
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
	if len(s.preview.attention) > 0 {
		add(s.preview.attention...)
	}
	if s.preview.prompt != nil {
		add(s.preview.prompt)
	}
	if len(s.preview.activity) > 0 {
		add(s.preview.activity...)
	}
	return rows
}

// caption is the preview below a list, whose row already has the title.
func (s *sessionCenterPane) caption(session conversation.Session, width int) kit.Stack {
	inset := previewInset(s.theme.Glyphs)
	facts := s.facts(session)
	place := fitWorkspace(session.Workspace, max(width-inset-text.Width(facts)-columnGap, 0), s.theme.Glyphs.Ellipsis)
	rows := append(kit.Stack{s.previewLine(joinStatusLabels(facts, place), s.theme.Subtle)}, s.activity(0)...)
	return kit.Stack{kit.Indent{Body: rows, Left: inset}}
}

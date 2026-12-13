package terminal

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type agentDashboard struct {
	currentID   string
	keys        *keymap.Map
	vim         bool
	searching   bool
	byWorkspace bool
	help        bool

	workspace       string
	model           string
	editor          composerContent
	completion      *promptCompletion
	target          agentTarget
	drafts          map[agentTarget]authoring.Message
	openingLabels   map[string]string
	queue           *workbench.Queue
	send            func(agentTarget, authoring.Message, bool) error
	runCommand      func(string, string, func())
	inputDialog     *presentationDialog
	commands        commandCatalog
	chooseWorkspace func()
	chooseWorktree  func()
	reviewOpenings  func()
	review          func()
	stopRun         func(conversation.Session, string)
	notice          func(string)

	previewID        string
	previewWorkspace string
	activeRunID      string
	waiting          []conversation.Interrupt
	preview          []text.Line
}

func (a *app) showDashboard() {
	b := a.sessions
	d := &agentDashboard{
		currentID: b.session.current.ID, workspace: b.session.current.Workspace.Path, model: modelLabel(a.options),
		keys: a.keys.application, vim: a.settings.UI.VimMode, drafts: b.agentDrafts,
		openingLabels: make(map[string]string),
		queue:         a.queue, send: a.sendAgentPrompt, chooseWorkspace: a.lifecycle.loadWorkspaceChoices,
		reviewOpenings: a.reviewAgentOpenings, notice: b.catalogNotice,
		editor: composerContent{ctx: a.ctx, attachments: a.composer.attachments, validate: a.validateMessageCapabilities, Editor: kit.NewEditor(kit.EditorConfig{
			Behavior: base.EditorConfig{MaxRows: 5, Clipboard: b.clipboard, Keys: a.composer.Controller().Keys()},
			Scope:    b.theme.Scope(), Glyphs: b.glyphs, Prompt: b.glyphs.Marker + " ",
		})},
	}
	d.review = func() { a.reviewAgentInterrupts(d) }
	if a.runtime.SupportsFeature(protocol.FeatureGit) {
		d.chooseWorktree = func() { a.chooseAgentWorktree(d) }
	}
	d.stopRun = func(session conversation.Session, runID string) {
		active := func() bool {
			if d.previewID != session.ID || d.activeRunID != runID {
				return false
			}
			return session.ID != d.currentID || a.runs.conversation().RunID() == runID &&
				a.runs.conversation().Phase() == conversation.Running && !a.runs.cancelPending()
		}
		if !active() {
			return
		}
		question := "Stop the current run in " + d.title(session) + "?"
		a.confirm.askWhile("Stop run", question, "Stop run", "", active, func() {
			if session.ID == d.currentID {
				a.runs.cancel()
				return
			}
			a.stopAgentRun(runID, "canceled by the terminal user")
		})
	}
	if err := a.registerAgentCommands(d); err != nil {
		a.message(err.Error())
		return
	}
	d.configureCompletion(a)
	b.showCatalog(d)
}

func (b *sessionBrowser) dashboardOpen() bool {
	return b.dialog.Open() && b.pane.dashboard != nil
}

func (b *sessionBrowser) previewSelected() {
	if b.dashboardOpen() {
		session, _ := b.pane.picker.Current()
		if session.ID != b.pane.dashboard.previewID {
			b.refreshPreview()
		}
	}
}

func (b *sessionBrowser) refreshPreview() {
	d := b.pane.dashboard
	selected, ok := b.pane.picker.Current()
	if d.previewWorkspace != selected.Workspace.Path {
		d.previewWorkspace = selected.Workspace.Path
		if d.target.sessionID != "" {
			d.completion.dismiss()
		}
	}
	if d.previewID != selected.ID {
		lostTarget := d.target.sessionID != "" && d.editor.Element().FocusedWithin() && !d.editor.Controller().Empty()
		d.previewID, d.preview = selected.ID, nil
		d.activeRunID = ""
		d.waiting = nil
		if d.target.workspace == "" {
			d.selectTarget(agentTarget{sessionID: selected.ID})
		}
		if lostTarget {
			b.pane.focusOverview()
			b.catalogNotice("selection changed · previous reply draft kept")
		}
	}
	if !ok {
		b.tasks.operations.Cancel(sessionPreviewOperation)
		return
	}
	b.tasks.application(sessionPreviewOperation, func(ctx context.Context) (conversation.SessionSnapshot, error) {
		return b.runtime.GetSession(ctx, selected.ID)
	}, func(snapshot conversation.SessionSnapshot, err error) {
		d.activeRunID = ""
		d.waiting = nil
		if err != nil {
			d.preview = []text.Line{text.Of("Preview unavailable · "+statusLineText(err.Error()), b.theme.Warning)}
		} else {
			if run, ok := snapshot.ActiveRun(); ok {
				d.activeRunID = run.ID
				d.waiting = snapshot.Interrupts
			}
			d.preview = agentPreview(snapshot, b.theme)
		}
		b.pane.Element().Invalidate()
	})
}

func dashboardPriority(status protocol.SessionStatus) int {
	switch status {
	case protocol.SessionStatusWaiting:
		return 0
	case protocol.SessionStatusRunning:
		return 1
	default:
		return 2
	}
}

func agentState(session conversation.Session) string {
	if session.Status == protocol.SessionStatusIdle && session.LastRootOutcome != "" {
		return string(session.LastRootOutcome)
	}
	return string(session.Status)
}

func (d *agentDashboard) matches(items []conversation.Session, query string) ([]conversation.Session, string) {
	rows := slices.Clone(items)
	prefix, value, found := strings.Cut(strings.ToLower(query), ":")
	value = strings.TrimSpace(value)
	switch {
	case found && prefix == "s":
		rows = slices.DeleteFunc(rows, func(session conversation.Session) bool {
			return !strings.HasPrefix(strings.ToLower(agentState(session)), value) &&
				!strings.HasPrefix(string(session.Status), value)
		})
		query = ""
	case found && prefix == "a":
		rows = slices.DeleteFunc(rows, func(session conversation.Session) bool {
			return !strings.Contains(strings.ToLower(d.title(session)), value) &&
				!strings.Contains(strings.ToLower(d.openingLabels[session.ID]), value)
		})
		query = ""
	}
	slices.SortStableFunc(rows, func(a, b conversation.Session) int {
		if d.byWorkspace && a.Workspace.Path != b.Workspace.Path {
			return strings.Compare(a.Workspace.Path, b.Workspace.Path)
		}
		if a.Status != b.Status {
			return cmp.Compare(dashboardPriority(a.Status), dashboardPriority(b.Status))
		}
		if a.Favorite != b.Favorite {
			if a.Favorite {
				return -1
			}
			return 1
		}
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	return rows, query
}

func (d *agentDashboard) showOpening(id string, message authoring.Message) {
	label := text.Of(statusLineText(promptSummary(message)), grid.Style{}).Truncate(wideDialogWidth, "…")
	d.openingLabels[id] = strings.Clone(label.String())
}

func (d *agentDashboard) title(session conversation.Session) string {
	if title := statusLineText(session.Title); title != "" {
		return title
	}
	return cmp.Or(d.openingLabels[session.ID], shortIdentity(session.ID))
}

func (d *agentDashboard) label(session conversation.Session) string {
	prefix := agentState(session)
	if session.ID == d.currentID {
		prefix += " · here"
	}
	if session.Favorite {
		prefix = "* " + prefix
	}
	if d.byWorkspace {
		prefix = workspaceName(displayWorkspace(session.Workspace)) + format.Separator + prefix
	}
	return prefix + format.Separator + d.title(session)
}

func (s *sessionCenterPane) agentIndicator(session conversation.Session) text.Line {
	dot, style := s.glyphs.Taken, s.theme.Accent
	switch session.Status {
	case protocol.SessionStatusWaiting:
		style = s.theme.Warning
	case protocol.SessionStatusIdle:
		style = outcomeStyle(s.theme, session.LastRootOutcome)
		if session.LastRootOutcome == "" {
			dot = s.glyphs.Free
		}
	}
	if count := s.dashboard.queue.WaitingCount(session.ID); count > 0 {
		dot += fmt.Sprintf(" +%d", count)
	}
	return text.Of(dot+" ", style)
}

func (s *sessionCenterPane) drawDashboardHeader(view grid.View) {
	counts := make(map[protocol.SessionStatus]int)
	for _, session := range s.catalog.items {
		counts[session.Status]++
	}
	group := "By status"
	if s.dashboard.byWorkspace {
		group = "By workspace"
	}
	if s.catalog.traversal.Cursor() != "" {
		group += " · loaded only"
	}
	x := view.Text(0, 0, fmt.Sprintf("%d waiting", counts[protocol.SessionStatusWaiting]), s.theme.Warning)
	x += view.Text(x, 0, fmt.Sprintf("   %d running", counts[protocol.SessionStatusRunning]), s.theme.Accent)
	x += view.Text(x, 0, fmt.Sprintf("   %d idle", counts[protocol.SessionStatusIdle]), s.theme.Text)
	x += view.Text(x, 0, "     "+group, s.theme.Subtle)
	width, _ := view.Size()
	location := "Dispatch in " + workspaceName(s.dashboard.workspace)
	if text.Width(location)+x+3 <= width {
		view.Text(width-text.Width(location), 0, location, s.theme.Accent)
	}
}

func (s *sessionCenterPane) drawAgentPreview(view grid.View, session conversation.Session) {
	w, h := view.Size()
	title := s.dashboard.title(session)
	if s.dashboard.currentID == session.ID {
		title += " · current session"
	}
	rows := []text.Line{text.Of(title, s.theme.Strong)}
	if h >= len(s.dashboard.preview)+3 {
		rows = append(rows, text.Of(displayWorkspace(session.Workspace), s.theme.Context),
			text.Of(joinStatusLabels(session.Model, string(session.Status), shortIdentity(session.ID)), s.theme.Subtle))
	}
	if s.dashboard.preview == nil {
		rows = append(rows, text.Of("Loading activity…", s.theme.Muted))
	} else {
		rows = append(rows, s.dashboard.preview...)
	}
	for i, row := range rows {
		if i >= h {
			break
		}
		if i == len(rows)-1 && i >= 3 {
			for offset, wrapped := range row.Truncate((h-i)*w, s.glyphs.Ellipsis).Wrap(w) {
				wrapped.Draw(view, 0, i+offset)
			}
		} else {
			row.Truncate(w, s.glyphs.Ellipsis).Draw(view, 0, i)
		}
	}
}

func agentPreview(snapshot conversation.SessionSnapshot, theme kit.Theme) []text.Line {
	var rows []text.Line
	add := func(value string, style grid.Style) {
		rows = append(rows, text.Of(statusLineText(value), style))
	}
	for _, interrupt := range snapshot.Interrupts {
		switch item := interrupt.(type) {
		case conversation.Question:
			add("Question · "+item.Title, theme.Warning)
		case conversation.Approval:
			add("Approval · "+item.Title, theme.Warning)
		}
	}
	if goal := snapshot.Goal; goal != nil {
		add("Goal · "+string(goal.Status)+" · "+goal.Objective, theme.Accent)
	}
	latest, ok := snapshot.LatestRun()
	if !ok {
		add("No runs yet", theme.Muted)
		return rows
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
	stats := joinStatusLabels(string(latest.Outcome.Status), countedNoun(latest.Usage.Steps, "step"), headerUsageLabel(latest.Usage))
	if children > 0 {
		stats += fmt.Sprintf(" · %d/%d subagents active", active, children)
	}
	add(stats, theme.Muted)
	if latest.Outcome.Status == runoutcome.Lost || latest.Outcome.Status == runoutcome.Failed {
		add(latest.Outcome.Explanation(), theme.Warning)
	}
	var prompt, activity string
	for _, block := range slices.Backward(snapshot.Transcript) {
		if block.RunID != latest.ID || block.Redacted {
			continue
		}
		if block.Kind == conversation.BlockUser {
			prompt = block.Text
			break
		}
		if activity != "" {
			continue
		}
		switch block.Kind {
		case conversation.BlockAssistant, conversation.BlockError, conversation.BlockNotice:
			activity = block.Text
		case conversation.BlockTool:
			if tool := block.Tool; tool != nil {
				activity = cmp.Or(tool.Summary, tool.Name)
			}
		}
	}
	if prompt != "" {
		add("You · "+prompt, theme.Context)
	}
	if activity != "" {
		add("Flame · "+activity, theme.Text)
	}
	return rows
}

package terminal

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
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
	drafts          map[agentTarget]base.EditorSnapshot
	openingLabels   map[string]string
	queue           *workbench.Queue
	send            func(agentTarget, authoring.Message, bool) error
	runCommand      func(string, string, func())
	inputDialog     *base.Dialog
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
	waitingRuns      transcriptHistory
}

func (a *app) showDashboard() {
	b := a.sessions
	d := &agentDashboard{
		currentID: b.session.current.ID, workspace: b.session.current.Workspace.Path, model: modelLabel(a.options),
		keys: a.keys.dashboard, vim: a.settings.UI.VimMode, drafts: b.agentDrafts,
		openingLabels: make(map[string]string), waitingRuns: newTranscriptHistory(),
		queue: a.queue, send: a.sendAgentPrompt, chooseWorkspace: a.lifecycle.loadWorkspaceChoices,
		reviewOpenings: a.reviewAgentOpenings, notice: b.catalogNotice,
		editor: composerContent{ctx: a.ctx, attachments: a.composer.attachments, validate: a.validateMessageCapabilities},
	}
	d.configureCompletion(a)
	d.editor.completedEditor = d.completion.equip(kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{Session: b.agentEdits, MaxRows: 5, Clipboard: b.clipboard, Keys: a.keys.editor},
		Scope:    b.theme.Scope(), Prompt: kit.Glyphs.Prompt,
	}))
	d.completion.present()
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
			a.stopAgentRun(session, runID, "canceled by the terminal user")
		})
	}
	if err := a.registerAgentCommands(d); err != nil {
		a.message(err.Error())
		return
	}
	b.showCatalog(d)
}

func (b *sessionBrowser) dashboardOpen() bool {
	return b.dialog != nil && b.dialog.Open() && b.pane.dashboard != nil
}

func (s *sessionCenterPane) selectAgent(selected conversation.Session) {
	d := s.dashboard
	if d.previewWorkspace != selected.Workspace.Path {
		d.previewWorkspace = selected.Workspace.Path
		if d.target.sessionID != "" && d.previewID == selected.ID {
			d.editor.popup.Refresh()
		}
	}
	if d.previewID != selected.ID {
		lostTarget := d.target.sessionID != "" && d.editor.Element().FocusedWithin() && !d.editor.Controller().Empty()
		d.previewID, s.preview, s.previewFailure = selected.ID, nil, ""
		d.activeRunID = ""
		d.waiting = nil
		if d.target.workspace == "" {
			d.selectTarget(agentTarget{sessionID: selected.ID})
		}
		if lostTarget {
			s.focusOverview()
			d.notice("selection changed · previous reply draft kept")
		}
	}
}

const dashboardCountGap = 3

func dashboardPriority(status protocol.SessionStatus) int {
	switch status {
	case protocol.SessionStatusWaiting:
		return 0
	case protocol.SessionStatusRunning, protocol.SessionStatusStopping, protocol.SessionStatusRecovering:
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

// notableState leaves out settled agents, which need no word. The others must
// not depend on the color of their dot.
func notableState(session conversation.Session) string {
	switch state := agentState(session); state {
	case string(protocol.SessionStatusIdle), string(runoutcome.Completed):
		return ""
	default:
		return state
	}
}

func (d *agentDashboard) sortSessions(rows []conversation.Session) {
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
}

func (s *sessionCenterPane) showOpening(id string, message authoring.Message) {
	label := text.Of(statusLineText(promptSummary(message)), grid.Style{}).Truncate(wideDialogWidth, "…")
	s.dashboard.openingLabels[id] = strings.Clone(label.String())
	// The catalog event can arrive before the dispatch receipt supplies the label.
	if slices.ContainsFunc(s.catalog.items, func(session conversation.Session) bool { return session.ID == id }) {
		s.reindexAgents()
	}
}

func (s *sessionCenterPane) reindexAgents() {
	rows, _ := s.matches(s.picker.Query().Text())
	s.picker.List().SetItems(rows)
}

func (d *agentDashboard) title(session conversation.Session) string {
	if title := statusLineText(session.Title); title != "" {
		return title
	}
	return cmp.Or(d.openingLabels[session.ID], untitledSession(session))
}

func (d *agentDashboard) label(session conversation.Session) string {
	var parts []string
	if d.byWorkspace {
		parts = append(parts, workspaceName(displayWorkspace(session.Workspace)))
	}
	if state := notableState(session); state != "" {
		parts = append(parts, state)
	}
	if session.ID == d.currentID {
		parts = append(parts, "here")
	}
	return strings.Join(append(parts, markFavorite(session, d.title(session))), format.Separator)
}

func (s *sessionCenterPane) agentIndicator(session conversation.Session) text.Line {
	dot, style := s.theme.Glyphs.Taken, s.theme.Accent
	switch session.Status {
	case protocol.SessionStatusWaiting:
		style = s.theme.Warning
	case protocol.SessionStatusIdle:
		style = outcomeStyle(s.theme, session.LastRootOutcome)
		switch session.LastRootOutcome {
		case runoutcome.Failed, runoutcome.Lost:
			dot = "!"
		case runoutcome.Canceled, runoutcome.TimedOut, "":
			dot = s.theme.Glyphs.Free
		}
	}
	if s.dashboard != nil {
		if count := s.dashboard.queue.WaitingCount(session.ID); count > 0 {
			dot += fmt.Sprintf(" +%d", count)
		}
	}
	return text.Of(dot+" ", style)
}

func (s *sessionCenterPane) drawDashboardHeader(view grid.View) {
	counts := make(map[protocol.SessionStatus]int)
	for _, session := range s.catalog.items {
		counts[session.Status]++
	}
	x := 0
	for _, state := range []struct {
		status protocol.SessionStatus
		style  grid.Style
	}{
		{protocol.SessionStatusWaiting, s.theme.Warning},
		{protocol.SessionStatusRunning, s.theme.Accent},
		{protocol.SessionStatusStopping, s.theme.Warning},
		{protocol.SessionStatusRecovering, s.theme.Warning},
		{protocol.SessionStatusIdle, s.theme.Muted},
	} {
		if n := counts[state.status]; n != 0 {
			x += view.Text(x, 0, fmt.Sprintf("%d %s", n, state.status), state.style) + dashboardCountGap
		}
	}
	var scope []string
	if s.dashboard.byWorkspace {
		scope = append(scope, "by workspace")
	}
	if s.catalog.traversal.Cursor() != "" {
		scope = append(scope, "loaded only")
	}
	x += view.Text(x, 0, strings.Join(scope, format.Separator), s.theme.Subtle)
	width, _ := view.Size()
	location := "Dispatch in " + workspaceName(s.dashboard.workspace)
	if text.Width(location)+x+dashboardCountGap <= width {
		view.Text(width-text.Width(location), 0, location, s.theme.Subtle)
	}
}

// sessionPreview holds what a session last did, in the look of the
// conversation it came from.
type sessionPreview struct {
	stats     string
	attention []text.Line
	prompt    *userMessageBlock
	activity  []grid.Drawable
}

func previewSession(snapshot conversation.SessionSnapshot, presentation blockPresentation) (*sessionPreview, error) {
	theme := presentation.Theme
	preview := &sessionPreview{}
	add := func(value string, style grid.Style) {
		preview.attention = append(preview.attention, text.Of(statusLineText(value), style))
	}
	history := newTranscriptHistory()
	history.ReplaceRuns(snapshot.Runs)
	for _, interrupt := range snapshot.Interrupts {
		add(history.requestTitle(interrupt, presentation.Theme.Glyphs), theme.Warning)
	}
	if goal := snapshot.Goal; goal != nil {
		add("Goal · "+string(goal.Status)+" · "+goal.Objective, theme.Accent)
		if reason := goal.Reason; reason != nil && reason.Code != goalworkflow.GoalReasonStoppedByUser {
			add(goalReason(*reason), theme.Text)
		}
	}
	latest, ok := snapshot.LatestRun()
	if !ok {
		add("No runs yet", theme.Muted)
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
	preview.stats = joinStatusLabels(countedNoun(latest.Usage.Steps, "step"), compactUsageLabel(latest.Usage, presentation.Theme.Glyphs))
	if children > 0 {
		add(fmt.Sprintf("%d/%d subagents active", active, children), theme.Muted)
	}
	if warning := outcomeWarning(latest.Outcome); warning != "" {
		add(warning, theme.Warning)
	}
	for _, block := range slices.Backward(snapshot.Transcript) {
		if block.RunID != latest.ID || block.Redacted {
			continue
		}
		if block.Kind == conversation.BlockUser {
			preview.prompt = newPromptExcerpt(theme, promptSource(block))
			break
		}
		if preview.activity != nil {
			continue
		}
		switch block.Kind {
		case conversation.BlockAssistant, conversation.BlockError, conversation.BlockNotice, conversation.BlockTool:
			var err error
			if preview.activity, err = presentation.present(block); err != nil {
				return nil, err
			}
			if tool, ok := preview.activity[0].(*toolBlock); ok {
				key := conversation.BlockKey(block.RunID, block.ID)
				tool.rows[0].awaiting = awaitedFromUser(snapshot.Interrupts, block.RunID, key, block.Tool.Builtin())
				tool.refresh(&tool.rows[0])
			}
		}
	}
	return preview, nil
}

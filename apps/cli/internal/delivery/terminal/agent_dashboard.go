package terminal

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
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
	inputDialog     modal
	commands        commandCatalog
	chooseWorkspace func()
	chooseWorktree  func()
	reviewOpenings  func()
	review          func()
	stopRun         func(conversation.Session, string)
	notice          func(string)

	theme            kit.Theme
	told             string
	previewWorkspace string
	activeRunID      string
	waiting          []conversation.Interrupt
	waitingRuns      transcriptHistory
}

func (a *app) showDashboard() {
	b := a.sessions
	d := &agentDashboard{
		theme: b.theme, currentID: b.session.current.ID, workspace: b.session.current.Workspace.Path, model: modelLabel(a.options),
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
			if b.pane.previewID != session.ID || d.activeRunID != runID {
				return false
			}
			return session.ID != d.currentID || a.runs.conversation().RunID() == runID &&
				a.runs.conversation().Busy() && !a.runs.cancelPending()
		}
		if !active() {
			return
		}
		a.confirm.askWhile("Stop this run?", "Stop run", d.title(session), active, func() {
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

// stoppable reports whether the selected agent has a Run that still works or
// waits. One that already stops needs no second request.
func (d *agentDashboard) stoppable(session conversation.Session) bool {
	return d.activeRunID != "" && (session.Status == protocol.SessionStatusRunning || session.Status == protocol.SessionStatusWaiting)
}

func (b *sessionBrowser) dashboardOpen() bool {
	return b.dialog != nil && b.dialog.Open() && b.pane.dashboard != nil
}

func (s *sessionCenterPane) selectAgent(selected conversation.Session, changed bool) {
	d := s.dashboard
	if d.previewWorkspace != selected.Workspace.Path {
		d.previewWorkspace = selected.Workspace.Path
		if d.target.sessionID != "" && !changed {
			d.editor.popup.Refresh()
		}
	}
	if changed {
		lostTarget := d.target.sessionID != "" && d.editor.Element().FocusedWithin() && !d.editor.Controller().Empty()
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
		return b.LastActivityAt.Compare(a.LastActivityAt)
	})
}

func (s *sessionCenterPane) showOpening(id string, message authoring.Message) {
	label := text.Of(statusLineText(promptSummary(message)), grid.Style{}).Truncate(dialogColumns, "…")
	s.dashboard.openingLabels[id] = strings.Clone(label.String())
	// The catalog event can arrive before the dispatch receipt supplies the label.
	if slices.ContainsFunc(s.catalog.items, func(session conversation.Session) bool { return session.ID == id }) {
		s.refreshRows()
	}
}

func (d *agentDashboard) title(session conversation.Session) string {
	if title := statusLineText(session.Title); title != "" {
		return title
	}
	return cmp.Or(d.openingLabels[session.ID], untitledSession(session))
}

// waitingReplies counts the replies that follow the current turn.
func (d *agentDashboard) waitingReplies(session conversation.Session) string {
	if count := d.queue.WaitingCount(session.ID); count > 0 {
		return fmt.Sprintf(" +%d", count)
	}
	return ""
}

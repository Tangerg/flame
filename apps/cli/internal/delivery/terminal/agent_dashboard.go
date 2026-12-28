package terminal

import (
	"cmp"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/kit"
)

type agentDashboard struct {
	currentID   string
	keys        *keymap.Map
	vim         bool
	mouse       bool
	searching   bool
	byWorkspace bool

	workspace       string
	model           modelCaption
	editor          composerContent
	completion      *promptCompletion
	target          agentTarget
	drafts          map[agentTarget]base.EditorSnapshot
	openingLabels   map[string]string
	unsent          func(id string) authoring.Message
	send            func(agentTarget, authoring.Message, bool) error
	runCommand      func(string, string, func())
	inputDialog     modal
	commands        commandCatalog
	chooseWorkspace func()
	chooseWorktree  func()
	reviewOpenings  func()
	review          func()
	openingReview   *agentReviewTarget
	stopRun         func(conversation.Session, protocol.CancelRunRequest)
	notices         notices

	theme            kit.Theme
	areas            []image.Rectangle
	said             notice
	previewWorkspace string
}

func (a *app) showDashboard() {
	b := a.sessions
	starting := a.startingOptions()
	model := composerModel(starting, a.unconnected(starting))
	d := &agentDashboard{
		theme: b.theme, currentID: b.session.Info.ID, workspace: b.session.Workspace.Path, model: model,
		keys: a.keys.dashboard, vim: a.settings.UI.VimMode, mouse: a.settings.UI.Mouse, drafts: b.agentDrafts,
		openingLabels: make(map[string]string), unsent: b.unsent,
		send: a.sendAgentPrompt, chooseWorkspace: a.lifecycle.loadWorkspaceChoices,
		reviewOpenings: a.reviewAgentOpenings, notices: b,
		editor: composerContent{ctx: a.ctx, validate: a.validateMessageCapabilities},
	}
	d.editor.local = a.localFiles(d.targetWorkspace)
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
	d.stopRun = func(session conversation.Session, request protocol.CancelRunRequest) {
		active := func() bool {
			if current, ok := b.pane.stopTarget(session); !ok || current != request {
				return false
			}
			return session.ID != d.currentID || a.runs.session.runID() == request.RunID &&
				a.runs.session.busy() && !a.runs.stopping()
		}
		if !active() {
			return
		}
		a.confirm.askWhile("Stop this run?", "Stop run", d.title(session), active, func() {
			if session.ID == d.currentID {
				a.runs.cancel()
				return
			}
			a.stopAgentRun(request)
		})
	}
	if err := a.registerAgentCommands(d); err != nil {
		a.status.warn(err.Error())
		return
	}
	b.showCatalog(d)
}

// The selected row and its preview can refresh at different times. A Stop
// belongs to the Run the user saw, including its original history.
func (s *sessionCenterPane) stopTarget(session conversation.Session) (protocol.CancelRunRequest, bool) {
	if s.preview == nil || s.preview.view.Info.Key() != session.Key() {
		return protocol.CancelRunRequest{}, false
	}
	view := s.preview.view
	request := view.CancelRequest(view.Info.ActiveRootID, "canceled by the terminal user")
	return request, request.Condition != ""
}

func (b *sessionBrowser) dashboardOpen() bool {
	return b.dialog != nil && b.dialog.Open() && b.pane.dashboard != nil
}

func (s *sessionCenterPane) selectAgent(selected conversation.Session, changed bool) {
	d := s.dashboard
	if d.openingReview != nil && !d.openingReview.matches(selected.SessionInfo) {
		d.openingReview = nil
	}
	if d.previewWorkspace != selected.Workspace.Path {
		d.previewWorkspace = selected.Workspace.Path
		if d.target.sessionID != "" && !changed {
			d.editor.popup.Refresh()
		}
	}
	if changed {
		lostTarget := d.target.sessionID != "" && d.editor.Element().FocusedWithin() && !d.editor.Controller().Empty()
		if d.target.workspace == "" {
			d.selectTarget(agentTarget{sessionID: selected.ID})
		}
		if lostTarget {
			s.focusOverview()
			d.notices.tell("selection changed · previous reply draft kept")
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

func (s *sessionCenterPane) sortAgents(rows []conversation.Session) {
	slices.SortStableFunc(rows, func(a, b conversation.Session) int {
		if s.dashboard.byWorkspace && a.Workspace.Path != b.Workspace.Path {
			return strings.Compare(a.Workspace.Path, b.Workspace.Path)
		}
		if left, right := s.standing(a), s.standing(b); left != right {
			return cmp.Compare(dashboardPriority(left), dashboardPriority(right))
		}
		if a.Preferences.Favorite != b.Preferences.Favorite {
			if a.Preferences.Favorite {
				return -1
			}
			return 1
		}
		return b.LastActivityAt.Compare(a.LastActivityAt)
	})
}

func (s *sessionCenterPane) showOpening(id string, message authoring.Message) {
	s.dashboard.openingLabels[id] = promptLabel(message)
	// The catalog event can arrive before the dispatch receipt supplies the label.
	if slices.ContainsFunc(s.catalog.items, func(session conversation.Session) bool { return session.ID == id }) {
		s.refreshRows()
	}
}

func (d *agentDashboard) title(session conversation.Session) string {
	return displayTitle(session, d.openingLabels[session.ID], promptLabel(d.unsent(session.ID)))
}

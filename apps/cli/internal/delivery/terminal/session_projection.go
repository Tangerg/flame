package terminal

import (
	"cmp"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

const (
	statusWorking           = "working"
	statusStopping          = "stopping"
	statusWaitingForAnswers = "waiting for your input"
)

func (l *sessionLifecycle) restore(snapshot conversation.SessionSnapshot) {
	if err := l.runs.restoreSnapshot(snapshot); err != nil {
		l.runs.fail(err)
		return
	}
	l.runs.execution.restQueue()
	if err := presentSnapshot(l.root.currentTranscript(), snapshot); err != nil {
		l.runs.fail(err)
		return
	}
	l.restoreActivity(snapshot, nil)
	l.steering.follow(snapshot)
}

// presentRecorded shows the conversation without what only this terminal has
// added to the page.
func (l *sessionLifecycle) presentRecorded() {
	current := l.runs.conversation()
	transcript := l.root.newTranscript()
	if err := presentSnapshot(transcript, conversation.SessionSnapshot{
		Session: l.state.current, Transcript: current.Blocks(), Runs: current.Runs(), Interrupts: current.Interrupts(),
	}); err != nil {
		transcript.Close()
		warnFailed(l.status, "show the recorded conversation", err)
		return
	}
	l.reader.restoreSource(transcript.restoreReading(l.root.currentTranscript(), l.reader.source))
	l.root.presentTranscript(transcript).Close()
}

func presentSnapshot(view *transcriptView, snapshot conversation.SessionSnapshot) error {
	view.SetRuns(snapshot.Runs)
	runs := make(map[string]conversation.Run, len(snapshot.Runs))
	for _, run := range snapshot.Runs {
		runs[run.ID] = run
	}
	turn := ""
	for _, block := range conversation.Readable(snapshot.Transcript) {
		if next := cmp.Or(runs[block.RunID].Lineage.RootRunID(), block.RunID); next != turn {
			view.endTurn(runs[turn])
			turn = next
		}
		var err error
		if block.Status == conversation.BlockStatusRunning {
			err = view.beginTool(block)
		} else {
			err = view.appendCompleted(block)
		}
		if err != nil {
			return fmt.Errorf("restore transcript block %s: %w", block.ID, err)
		}
	}
	latest, _ := snapshot.LatestRun()
	if turn != latest.ID {
		view.endTurn(runs[turn])
	}
	view.endTurn(latest)
	view.showAwaitedDecisions(snapshot.Interrupts)
	view.SealToolGroups()
	return nil
}

type sessionProjection struct {
	conversation *conversation.Conversation
	transcript   *transcriptView
}

func (s sessionProjection) close() {
	if s.transcript != nil {
		s.transcript.Close()
	}
}

func (l *sessionLifecycle) projectSession(snapshot conversation.SessionSnapshot) (sessionProjection, error) {
	if err := snapshot.Validate(); err != nil {
		return sessionProjection{}, err
	}
	projection := conversation.New()
	err := projection.RestoreSnapshot(snapshot)
	if err != nil {
		return sessionProjection{}, err
	}
	transcript := l.root.newTranscript()
	if err := presentSnapshot(transcript, snapshot); err != nil {
		transcript.Close()
		return sessionProjection{}, err
	}
	return sessionProjection{conversation: projection, transcript: transcript}, nil
}

func (a *app) newTranscript() *transcriptView {
	transcript := newTranscriptView(a.appearance, a.settings.UI.TranscriptRetain, a.transcript.details, &a.media)
	transcript.promptMargin = a.transcript.promptMargin
	return transcript
}

// The current stream operation stays alive: recovery attached the replacement
// stream before taking this snapshot, so canceling it here would reopen a gap.
func (l *sessionLifecycle) reconcileRunSnapshot(snapshot conversation.SessionSnapshot, previews *transcriptView, ended string) error {
	if snapshot.Session.ID != l.state.current.ID {
		return fmt.Errorf("reconcile run snapshot: session %s does not match %s", snapshot.Session.ID, l.state.current.ID)
	}
	projection, err := l.projectSession(snapshot)
	if err != nil {
		return fmt.Errorf("reconcile run snapshot: %w", err)
	}

	if previews != nil {
		if err := projection.transcript.retainPreviews(snapshot, previews, ended); err != nil {
			projection.close()
			return fmt.Errorf("reconcile previews: %w", err)
		}
	}
	previous := l.runs.conversation()
	l.prepareSessionProjectionReplacement(snapshot.Session, projection)
	l.setActiveSession(snapshot.Session)
	l.runs.adoptProjection(projection.conversation)
	previousTranscript := l.root.presentTranscript(projection.transcript)
	l.header.SetGoal(snapshot.Goal)
	l.activity.Set(projection.conversation.PlanItems())
	l.status.setRunningDescendants(projection.conversation.RunningDescendants())
	previousTranscript.Close()

	r := l.runs
	switch projection.conversation.Phase() {
	case conversation.Idle:
		// Publish the outcome with the snapshot. Teardown and later catalog
		// refreshes can finish after the user has already issued a command.
		r.settleCurrentRunStatus()
	case conversation.Running:
		active, _ := projection.conversation.CurrentRun()
		r.status.observeRun(active)
		// Runtime accrues active time at segment boundaries. Snapshots and
		// preview retirement within the same segment must not restart its clock.
		if previous.Phase() != conversation.Running || previous.RunID() != active.ID ||
			r.execution.clock.carried != active.ActiveDuration() {
			r.execution.clock.start(active.ActiveDuration(), time.Now())
		}
		r.showRunProgress(active)
	case conversation.Waiting:
		r.observeCurrentRunStatus()
		if r.prompts.review == nil {
			r.openInterrupts(snapshot.Interrupts)
		}
		r.status.note(statusWaitingForAnswers)
	}
	r.link.refreshOpenTimeline()
	l.steering.follow(snapshot)
	l.runs.syncAnimation()
	return nil
}

func (l *sessionLifecycle) restoreActivity(snapshot conversation.SessionSnapshot, previous *conversation.Conversation) {
	current := l.runs.conversation()
	l.activity.Set(current.PlanItems())
	l.header.SetGoal(snapshot.Goal)
	// The same settled Run can gain usage details without superseding command feedback.
	if previous != nil && !previous.Busy() && !current.Busy() &&
		previous.RunID() == current.RunID() && previous.Outcome().Equal(current.Outcome()) {
		l.runs.observeCurrentRunStatus()
	} else {
		l.status.Reset()
		l.runs.resumeRestored(snapshot)
	}
	l.status.setRunningDescendants(current.RunningDescendants())
}

func (r *runs) observeCurrentRunStatus() {
	run, ok := r.execution.conversation.CurrentRun()
	if ok {
		r.status.observeRun(run)
	}
}

func (r *runs) settleCurrentRunStatus() {
	run, ok := r.execution.conversation.CurrentRun()
	if ok {
		r.status.settled(run)
	}
}

// displayTitle names a session without a title by what the user wrote for it.
func displayTitle(session conversation.Session, written ...string) string {
	return cmp.Or(statusLineText(session.Title), cmp.Or(written...), "Untitled")
}

func (l *sessionLifecycle) setActiveSession(session conversation.Session) {
	changed := l.state.current.ID != session.ID
	l.state.current = session
	l.root.presentSession(session, changed)
	l.confirm.withdrawUnavailable()
}

func (a *app) presentSession(session conversation.Session, changed bool) {
	if changed {
		a.screens.approvals.changeSession()
		a.shellPicker.shells = nil
		a.refreshShells()
	}
	a.header.SetSession(session)
	if a.prompt != nil {
		if changed {
			a.prompt.clearNotice()
		}
		a.presentOptions()
	}
	a.setWindowTitle()
}

// displayOptions resolves the defaults only to show them. A submission keeps the
// empty override, so the Runtime selects the model when it admits the Run.
func (a *app) displayOptions() authoring.RunOptions {
	session := a.lifecycle.state.current
	if a.options.Model != "" || session.Model == "" {
		return a.startingOptions()
	}
	options := a.options
	options.Provider, options.Model, options.ReasoningEffort = session.Provider, session.Model, session.ReasoningEffort
	return options
}

// startingOptions are those of a new session.
func (a *app) startingOptions() authoring.RunOptions {
	options := a.options
	if options.Model == "" {
		chosen := a.runtime.Discovery().DefaultModel
		options.Provider, options.Model, options.ReasoningEffort = chosen.Provider, chosen.Model, chosen.ReasoningEffort
	}
	return options
}

// missingProvider names the provider that the current model needs, if it is
// known not to be connected.
func (a *app) missingProvider() string { return a.unconnected(a.displayOptions()) }

func (a *app) unconnected(options authoring.RunOptions) string {
	provider, known := a.catalog.Provider(options.Provider)
	if !known || models.Connected(provider) {
		return ""
	}
	return provider.ID
}

func notConnected(provider string) string { return provider + " is not connected" }

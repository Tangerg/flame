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

func (l *sessionLifecycle) restore() {
	l.runs.restQueue()
	if err := l.root.currentTranscript().show(l.state.View); err != nil {
		l.runs.fail(err)
		return
	}
	l.restoreActivity(nil)
	l.steering.follow()
}

// presentRecorded removes the echo of a prompt that did not become a Run.
func (l *sessionLifecycle) presentRecorded() {
	transcript := l.root.newTranscript(l.root.currentTranscript().readingHistory())
	if !l.state.cleared {
		if err := transcript.show(l.state.View); err != nil {
			transcript.Close()
			warnFailed(l.status, "show the recorded conversation", err)
			return
		}
	}
	l.reader.restoreSource(transcript.restoreReading(l.root.currentTranscript(), l.reader.source))
	l.root.presentTranscript(transcript).Close()
}

func (t *transcriptView) show(view conversation.View) error {
	t.history = indexRuns(view.Items.Runs)
	turn := ""
	for _, block := range conversation.Readable(view.Transcript()) {
		if next := t.history.rootOf(block.RunID); next != turn {
			t.endTurn(turn)
			turn = next
		}
		var err error
		if block.Status == conversation.BlockStatusRunning {
			err = t.beginTool(block)
		} else {
			err = t.appendCompleted(block)
		}
		if err != nil {
			return fmt.Errorf("show transcript block %s: %w", block.ID, err)
		}
	}
	latest, _ := view.LatestRun()
	if turn != latest.ID {
		t.endTurn(turn)
	}
	t.endTurn(latest.ID)
	t.showAwaitedDecisions(view.Interrupts)
	t.sealToolGroup()
	return nil
}

func (l *sessionLifecycle) renderTranscript(view conversation.View, readingHistory bool) (*transcriptView, error) {
	transcript := l.root.newTranscript(readingHistory)
	if err := transcript.show(view); err != nil {
		transcript.Close()
		return nil, err
	}
	return transcript, nil
}

func (a *app) newTranscript(readingHistory bool) *transcriptView {
	retain := a.settings.UI.TranscriptRetain
	if readingHistory {
		retain = keepLoadedHistory
	}
	transcript := newTranscriptView(a.appearance, retain, a.transcript.details, &a.media)
	transcript.promptMargin = a.transcript.promptMargin
	return transcript
}

func (l *sessionLifecycle) renderWithPreviews(view conversation.View, previews *transcriptView, ended string, readingHistory bool) (*transcriptView, error) {
	transcript, err := l.renderTranscript(view, readingHistory)
	if err != nil {
		return nil, err
	}
	if previews != nil {
		if err := transcript.retainPreviews(view, previews, ended); err != nil {
			transcript.Close()
			return nil, fmt.Errorf("reconcile previews: %w", err)
		}
	}
	return transcript, nil
}

// The stream already owns this observation. Keep it alive when replacing
// the transcript so a later change cannot fall between two watches.
func (l *sessionLifecycle) reconcileRunSnapshot(view conversation.View, previews *transcriptView, ended string) error {
	transcript, err := l.renderWithPreviews(view, previews, ended, l.root.currentTranscript().readingHistory())
	if err != nil {
		return err
	}
	previous, running := l.state.runID(), l.state.running()
	l.prepareReplacement(view, transcript)
	l.adopt(view)
	l.runs.releaseObservedOpening()
	l.root.presentTranscript(transcript).Close()

	r := l.runs
	switch {
	case l.state.waiting():
		r.awaitAnswers()
	case l.state.running():
		active, _ := view.ActiveRun()
		duration, err := conversation.ActiveDuration(active)
		if err != nil {
			return err
		}
		// Runtime accrues active time at segment boundaries. Preview retirement
		// within the same segment must not restart the clock.
		if !running || previous != active.ID || r.execution.clock.carried != duration {
			r.execution.clock.start(duration, time.Now())
		}
		r.showRunProgress(active)
	default:
		r.settleCurrentRunStatus()
	}
	r.link.refreshOpenTimeline()
	r.syncAnimation()
	return nil
}

func (l *sessionLifecycle) restoreActivity(previous *sessionState) {
	// The same settled Run can gain usage details without superseding command feedback.
	if previous != nil && previous.Info.Key() == l.state.Info.Key() && !previous.busy() && !l.state.busy() &&
		previous.runID() == l.state.runID() && previous.outcome().Equal(l.state.outcome()) {
		return
	}
	l.status.Reset()
	l.runs.resumeRestored()
}

func (r *runs) settleCurrentRunStatus() {
	if _, ok := r.session.currentRun(); ok {
		r.status.settled()
	}
}

func (l *sessionLifecycle) adopt(view conversation.View) {
	changed := l.state.Info.ID != view.Info.ID
	l.state.View = view
	if b := l.sessions; b.dialog != nil && b.dialog.Open() && b.pane.previewID == view.Info.ID {
		b.presentPreview(view, nil)
	}
	l.root.presentSession(changed)
	l.confirm.withdrawUnavailable()
	l.activity.refresh()
}

// displayTitle names a session without a title by what the user wrote for it.
func displayTitle(session conversation.Session, written ...string) string {
	return cmp.Or(statusLineText(session.Title), cmp.Or(written...), "Untitled")
}

func (a *app) presentSession(changed bool) {
	if changed {
		a.screens.approvals.changeSession()
		a.shellPicker.shells = nil
		a.refreshShells()
	}
	if a.prompt != nil {
		if changed {
			a.prompt.clearNotice()
			a.presentOptions()
		} else {
			a.refreshSessionModel()
		}
	}
	a.setWindowTitle()
}

// displayOptions resolves the defaults only to show them. A submission keeps the
// empty override, so the Runtime selects the model when it admits the Run.
func (a *app) displayOptions() authoring.RunOptions {
	model := a.lifecycle.state.Session().DefaultModel()
	if a.options.Model != "" || model.Model == "" {
		return a.startingOptions()
	}
	options := a.options
	options.Provider, options.Model, options.ReasoningEffort = model.Provider, model.Model, model.ReasoningEffort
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

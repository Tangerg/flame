package terminal

import (
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

const (
	statusWorking           = "working"
	statusCanceling         = "canceling"
	statusWaitingForAnswers = "waiting for your input"
)

func (l *sessionLifecycle) restore(snapshot conversation.SessionSnapshot) {
	if err := l.runs.restoreSnapshot(snapshot); err != nil {
		l.runs.fail(err)
		return
	}
	if err := presentSnapshot(l.root.currentTranscript(), snapshot); err != nil {
		l.runs.fail(err)
		return
	}
	l.restoreActivity(snapshot, nil)
	l.steering.restoreSteerReceipts(snapshot)
}

func presentSnapshot(view *transcriptView, snapshot conversation.SessionSnapshot) error {
	view.SetRuns(snapshot.Runs)
	for _, block := range snapshot.Transcript {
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
	if err := view.reconcilePendingQuestions(snapshot.Interrupts); err != nil {
		return fmt.Errorf("restore pending questions: %w", err)
	}
	view.showPendingApprovals(snapshot.Interrupts)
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
	return newTranscriptView(a.appearance, a.settings.UI.TranscriptRetain, a.transcript.details, &a.media)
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
			r.execution.clock.carried != active.Usage.Duration {
			r.execution.clock.start(active.Usage.Duration, time.Now())
		}
		if r.cancelPending() || r.queuedDispatchCanceling() {
			r.status.active(statusCanceling)
		} else {
			r.status.active(runActivity(active, statusWorking))
			if n := len(snapshot.Transcript); n > 0 {
				block := snapshot.Transcript[n-1]
				if block.Status == conversation.BlockStatusRunning {
					r.noteBlockStarted(block.RunID, block)
				}
			}
		}
	case conversation.Waiting:
		r.observeCurrentRunStatus()
		if r.prompts.review == nil {
			r.openInterrupts(snapshot.Interrupts)
		}
		r.status.note(statusWaitingForAnswers)
	}
	r.link.refreshOpenTimeline()
	l.steering.restoreSteerReceipts(snapshot)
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

func displayTitle(session conversation.Session) string {
	if strings.TrimSpace(session.Title) == "" {
		return "untitled"
	}
	return session.Title
}

func (l *sessionLifecycle) setActiveSession(session conversation.Session) {
	changed := l.state.current.ID != session.ID
	l.state.current = session
	l.root.presentSession(session, changed)
}

func (a *app) presentSession(session conversation.Session, changed bool) {
	if changed {
		a.screens.approvals.changeSession()
		a.shellPicker.shells = nil
		a.refreshShells()
	}
	a.header.SetSession(session)
	if a.prompt != nil {
		a.prompt.SetOptions(a.displayOptions())
	}
	a.setWindowTitle()
}

func (a *app) displayOptions() authoring.RunOptions {
	// Only the displayed choice resolves defaults. Submission preserves the empty
	// override so Runtime selects the effective model at admission.
	options := a.options
	if options.Provider == "" && options.Model == "" {
		session := a.lifecycle.state.current
		options.Provider, options.Model = session.Provider, session.Model
		options.ReasoningEffort = session.ReasoningEffort
		if options.Provider == "" && options.Model == "" {
			options.Provider, options.Model = a.runtimeModel.Provider, a.runtimeModel.Model
		}
	}
	return options
}

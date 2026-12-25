package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type sessionState struct {
	current   conversation.Session
	context   *sessionContextLease
	freshness sessionFreshness
	change    *sessionChange
}

type sessionFreshness uint8

const (
	sessionObserved sessionFreshness = iota
	sessionStale
	sessionMissing
)

func (s *sessionState) invalidate() bool {
	if s.freshness == sessionMissing {
		return false
	}
	s.freshness = sessionStale
	return true
}

type openingReceipt struct {
	SessionID string
	RunID     string
	CommandID authoring.CommandID
}

type executionState struct {
	conversation  *conversation.Conversation
	opening       *openingReceipt
	pendingCancel *pendingCancellation
	stopClock     func()
	clock         activeDurationClock
	queue         queueProgress
}

// queueProgress decides when the next prompt goes out by itself: once after a
// Run that completed. After any other end, and in a session that was at rest
// when it was opened, the queue waits for the user.
type queueProgress struct {
	// passed is the last Run that the queue has already gone on from.
	passed string
	// called reports that the user asked for the next prompt.
	called bool
}

func (q queueProgress) due(latest conversation.Run) bool {
	return q.called || latest.Outcome.Kind == runoutcome.Completed && latest.ID != q.passed
}

func (e *executionState) nextPromptDue() bool {
	latest, _ := e.conversation.CurrentRun()
	return e.queue.due(latest)
}

func (e *executionState) advanceQueue() {
	latest, _ := e.conversation.CurrentRun()
	e.queue = queueProgress{passed: latest.ID}
}

// restQueue starts a visit. The prompts behind a Run that is still active go on
// after it.
func (e *executionState) restQueue() {
	e.queue = queueProgress{}
	if !e.conversation.Busy() {
		e.advanceQueue()
	}
}

func (e *executionState) cancelTarget() string {
	if runID := e.conversation.RunID(); runID != "" {
		return runID
	}
	if e.opening != nil {
		return e.opening.RunID
	}
	return ""
}

type promptActions struct {
	deferred, active, preparing, canSteer, held, unanswered bool
}

// A terminal snapshot can arrive before the watch closes or the session
// refresh settles. Accept drafts into the queue throughout that interval.
func (r *runs) promptActions() promptActions {
	current := r.conversation()
	return promptActions{
		deferred:   r.runAdmissionBlocked(),
		active:     current.Busy(),
		preparing:  r.tasks.operations.Active(inputPreparationOperation),
		canSteer:   current.SteerCondition() != "",
		held:       r.session.current.Held(),
		unanswered: unanswered(current.Outcome()),
	}
}

func (r *runs) runAdmissionBlocked() bool {
	return r.blocksAdmission() || r.runtimeChangeBlocksRunAdmission()
}

func (r *runs) runtimeChangeBlocksRunAdmission() bool {
	return r.session.freshness == sessionMissing || r.tasks.operations.BlocksRunAdmission()
}

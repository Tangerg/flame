package terminal

import (
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type sessionState struct {
	conversation.View
	starting  bool
	cleared   bool
	context   *sessionContextLease
	freshness sessionFreshness
	change    *sessionChange
}

func (s *sessionState) busy() bool {
	return s.starting || s.Info.ActiveRootID != ""
}

func (s *sessionState) waiting() bool {
	run, _ := s.ActiveRun()
	return run.Status == protocol.RunStatusWaiting
}

func (s *sessionState) running() bool {
	return s.busy() && !s.waiting()
}

// A prompt in transit has no Run. Clearing the screen hides the previous
// outcome until the next turn without changing the recorded conversation.
func (s *sessionState) currentRun() (protocol.Run, bool) {
	if s.starting || s.cleared {
		return protocol.Run{}, false
	}
	return s.LatestRun()
}

func (s *sessionState) runID() string {
	run, _ := s.currentRun()
	return run.ID
}

func (s *sessionState) outcome() conversation.Outcome {
	run, _ := s.currentRun()
	return conversation.OutcomeOf(run)
}

func (s *sessionState) steerCondition() string {
	run, _ := s.ActiveRun()
	return run.Actions.Steer.Condition
}

func (s *sessionState) cancelCondition() string {
	run, _ := s.ActiveRun()
	return run.Actions.Cancel.Condition
}

// A new Run starts from the context that the last one left.
func (s *sessionState) contextTokens() string {
	if !s.cleared {
		for _, run := range slices.Backward(s.Items.Runs) {
			if run.ParentRunID == "" && run.ContextTokens != "" {
				return run.ContextTokens
			}
		}
	}
	return ""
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
	RunID  string
	Prompt authoring.PromptID
}

type executionState struct {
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
	// called is the prompt that the user asked for.
	called authoring.PromptID
}

func (q queueProgress) due(next authoring.PromptID, latest protocol.Run) bool {
	return q.called == next || conversation.OutcomeOf(latest).Kind == runoutcome.Completed && latest.ID != q.passed
}

func (r *runs) advanceQueue() {
	r.execution.queue = queueProgress{passed: r.session.runID()}
}

// The prompts behind a Run still active when a visit starts go on after it.
func (r *runs) restQueue() {
	r.execution.queue = queueProgress{}
	if !r.session.busy() {
		r.advanceQueue()
	}
}

func (r *runs) cancelTarget() string {
	if runID := r.session.runID(); runID != "" {
		return runID
	}
	if r.execution.opening != nil {
		return r.execution.opening.RunID
	}
	return ""
}

type promptActions struct {
	blocked, deferred, active, preparing, canSteer, held, due, unanswered bool
}

// A draft can wait behind a Run, but it cannot enter the queue while
// the session it would belong to is missing or changing.
func (r *runs) promptBlocker() error {
	if r.tasks.operations.Active(sessionChangeOperation) {
		return sessionChangeOperation.busy()
	}
	if r.session.freshness == sessionMissing {
		return errSessionRequiredForPrompt
	}
	return nil
}

// A terminal snapshot can arrive before the watch closes or the session
// refresh settles. Accept drafts into the queue throughout that interval.
func (r *runs) promptActions() promptActions {
	current := r.session
	return promptActions{
		blocked:    r.promptBlocker() != nil,
		deferred:   r.runAdmissionBlocked(),
		active:     current.busy(),
		preparing:  r.tasks.operations.Active(inputPreparationOperation),
		canSteer:   current.steerCondition() != "",
		held:       r.session.Session().Held(),
		due:        r.nextPromptDue(),
		unanswered: current.outcome().Unanswered(),
	}
}

func (r *runs) runAdmissionBlocked() bool {
	return r.blocksAdmission() || r.runtimeChangeBlocksRunAdmission()
}

func (r *runs) runtimeChangeBlocksRunAdmission() bool {
	return r.session.freshness == sessionMissing || r.tasks.operations.BlocksRunAdmission()
}

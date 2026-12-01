package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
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

func (r *runs) runAdmissionBlocked() bool {
	return r.blocksAdmission() || r.runtimeChangeBlocksRunAdmission()
}

func (r *runs) runtimeChangeBlocksRunAdmission() bool {
	return r.session.freshness != sessionObserved || r.tasks.operations.BlocksRunAdmission()
}

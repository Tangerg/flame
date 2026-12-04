package schedule

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// Only a captured manual command or cron occurrence can supply the input for dispatch.
type RunRequest interface {
	ScheduleID() string
	EventVersion() string
	Execution() Execution
	FiredAt() time.Time
	SessionID() identity.SessionID
	RunID() identity.RunID
	Invocation() framecall.Invocation
	validateCapture() error
}

type runCapture struct {
	execution  Execution
	firedAt    time.Time
	sessionID  identity.SessionID
	runID      identity.RunID
	invocation framecall.Invocation
}

func (c runCapture) validateCapture() error {
	if err := extension.ValidateInvocation(c.invocation); err != nil {
		return err
	}
	if c.sessionID.IsZero() || c.runID.IsZero() {
		return errors.New("schedule: captured Session and Run identities are required")
	}
	if c.firedAt.IsZero() {
		return errors.New("schedule: firing time is required")
	}
	return nil
}

func (c runCapture) Execution() Execution             { return c.execution }
func (c runCapture) FiredAt() time.Time               { return c.firedAt }
func (c runCapture) SessionID() identity.SessionID    { return c.sessionID }
func (c runCapture) RunID() identity.RunID            { return c.runID }
func (c runCapture) Invocation() framecall.Invocation { return c.invocation }

func (s Schedule) AcceptRun(firedAt time.Time) (Schedule, error) {
	if firedAt.Before(s.createdAt) {
		return Schedule{}, errRunBeforeCreation
	}
	next, err := s.advanceRevision()
	if err != nil {
		return Schedule{}, err
	}
	if firedAt.After(next.lastRunAt) {
		next.lastRunAt = firedAt
	}
	return next, nil
}

var errRunBeforeCreation = errors.New("schedule: recorded run precedes creation")

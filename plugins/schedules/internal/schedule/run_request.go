package schedule

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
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

type RunReference struct {
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId"`
}

func NewRunReference(request RunRequest) RunReference {
	return RunReference{SessionID: request.SessionID().String(), RunID: request.RunID().String()}
}

func (r RunReference) Validate() error {
	return errors.Join(identity.ValidateSession(r.SessionID), identity.ValidateRun(r.RunID))
}

type AcceptedRun struct {
	RunReference
	FiredAt instant.Timestamp `json:"firedAt" jsonschema:"format=date-time"`
}

func (s Schedule) AcceptRun(request RunRequest) (Schedule, error) {
	firedAt := request.FiredAt()
	if firedAt.Before(s.createdAt) {
		return Schedule{}, errRunBeforeCreation
	}
	next, err := s.advanceRevision()
	if err != nil {
		return Schedule{}, err
	}
	// A delayed acceptance cannot replace a newer firing. At the same instant,
	// the committed acceptance order identifies the last original conversation.
	if !firedAt.Before(next.latestRun.FiredAt.Time) {
		next.latestRun = AcceptedRun{RunReference: NewRunReference(request), FiredAt: instant.Timestamp{Time: firedAt}}
	}
	return next, nil
}

var errRunBeforeCreation = errors.New("schedule: recorded run precedes creation")

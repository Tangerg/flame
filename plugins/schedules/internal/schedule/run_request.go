package schedule

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// Only a captured manual command or cron occurrence can supply the input for dispatch.
type RunRequest interface {
	ScheduleID() string
	EventVersion() string
	Execution() Execution
	FiredAt() time.Time
	Invocation() framecall.Invocation
	Scope() string
	validateCapture() error
}

type runCapture struct {
	execution  Execution
	firedAt    time.Time
	invocation framecall.Invocation
	scope      string
}

func (c runCapture) validateCapture() error {
	if err := extension.ValidateInvocation(c.invocation); err != nil {
		return err
	}
	if c.scope == "" {
		return errors.New("schedule: missing command scope")
	}
	if c.firedAt.IsZero() {
		return errors.New("schedule: firing time is required")
	}
	return nil
}

func (c runCapture) Scope() string                    { return c.scope }
func (c runCapture) Execution() Execution             { return c.execution }
func (c runCapture) FiredAt() time.Time               { return c.firedAt }
func (c runCapture) Invocation() framecall.Invocation { return c.invocation }

type RunReference struct {
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId"`
}

func (r RunReference) Validate() error {
	return errors.Join(identity.ValidateSession(r.SessionID), identity.ValidateRun(r.RunID))
}

type AcceptedRun struct {
	RunReference
	FiredAt time.Time `json:"firedAt"`
}

func (s Schedule) AcceptRun(request RunRequest, ref RunReference) (Schedule, error) {
	if request.ScheduleID() != s.ID() {
		return Schedule{}, errors.New("schedule: firing belongs to a different schedule")
	}
	if err := ref.Validate(); err != nil {
		return Schedule{}, err
	}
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
	if !firedAt.Before(next.latestRun.FiredAt) {
		next.latestRun = AcceptedRun{RunReference: ref, FiredAt: firedAt}
	}
	return next, nil
}

var errRunBeforeCreation = errors.New("schedule: recorded run precedes creation")

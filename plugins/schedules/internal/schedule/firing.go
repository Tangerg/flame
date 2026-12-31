package schedule

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/samber/lo"
)

// ErrPending reports a firing whose outcome is not yet known.
var ErrPending = errors.New("schedule: the firing has no confirmed outcome yet")

type RunReference struct {
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId"`
}

func (r RunReference) Validate() error {
	return errors.Join(identity.ValidateSession(r.SessionID), identity.ValidateRun(r.RunID))
}

// Capture is the work of a pending firing and the call it is done for. A later
// edit of the schedule cannot change it.
type Capture struct {
	Execution  Execution            `json:"execution"`
	Invocation framecall.Invocation `json:"invocation"`
}

// A firing has one pending action (Capture or WithdrawnBy) or one outcome
// (Run or Refusal). Retirement removes a withdrawn occurrence.
type FiringSnapshot struct {
	Version    string
	ScheduleID string
	// DueAt is empty for a requested run.
	DueAt       time.Time
	FiredAt     time.Time
	Capture     *Capture
	WithdrawnBy string
	Run         *RunReference
	Refusal     *protocol.FailureData
}

// Firing is one start of a schedule, either an occurrence of its recurrence or
// a run that was requested. It ends once.
type Firing struct{ state FiringSnapshot }

func RestoreFiring(state FiringSnapshot) (Firing, error) {
	if state.Version == "" {
		return Firing{}, errors.New("schedule: a firing needs its version")
	}
	if err := ValidateID(state.ScheduleID); err != nil {
		return Firing{}, err
	}
	state.DueAt, state.FiredAt = canonicalTime(state.DueAt), canonicalTime(state.FiredAt)
	if state.FiredAt.IsZero() || state.FiredAt.Before(state.DueAt) {
		return Firing{}, errors.New("schedule: a firing cannot precede its due time")
	}
	if lo.Count([]bool{state.Capture != nil, state.WithdrawnBy != "", state.Run != nil, state.Refusal != nil}, true) != 1 {
		return Firing{}, errors.New("schedule: a firing needs exactly one pending action or outcome")
	}
	var err error
	switch {
	case state.Capture != nil:
		err = errors.Join(state.Capture.Execution.validate(), extension.ValidateInvocation(state.Capture.Invocation))
	case state.WithdrawnBy != "":
		if state.DueAt.IsZero() {
			return Firing{}, errors.New("schedule: only automatic occurrences can be withdrawn")
		}
	case state.Run != nil:
		err = state.Run.Validate()
	default:
		err = protocol.ValidateWireTree(*state.Refusal)
	}
	if err != nil {
		return Firing{}, err
	}
	return Firing{state: state}, nil
}

// Fire captures the occurrence that is due and moves the schedule on to its
// next one. The definition stays as it is, and so does its revision.
func (s Schedule) Fire(at time.Time, invocation framecall.Invocation) (Firing, Schedule, error) {
	if !s.Enabled() {
		return Firing{}, Schedule{}, errors.New("schedule: a paused schedule has no occurrence")
	}
	firing, err := s.capture(fmt.Sprintf("%s:%d", s.id, s.nextRunAt.UnixMilli()), s.nextRunAt, at, invocation)
	if err != nil {
		return Firing{}, Schedule{}, err
	}
	if err := s.reschedule(true, at); err != nil {
		return Firing{}, Schedule{}, err
	}
	return firing, s, nil
}

// Request captures a run that a command asks for now. It leaves the timetable
// as it is.
func (s Schedule) Request(command string, at time.Time, invocation framecall.Invocation) (Firing, error) {
	return s.capture(command, time.Time{}, at, invocation)
}

func (s Schedule) capture(version string, dueAt, firedAt time.Time, invocation framecall.Invocation) (Firing, error) {
	return RestoreFiring(FiringSnapshot{
		Version: version, ScheduleID: s.ID(), DueAt: dueAt, FiredAt: firedAt,
		Capture: &Capture{Execution: s.execution(), Invocation: invocation},
	})
}

func (f Firing) Snapshot() FiringSnapshot { return f.state }
func (f Firing) Version() string          { return f.state.Version }
func (f Firing) ScheduleID() string       { return f.state.ScheduleID }
func (f Firing) Requested() bool          { return f.state.DueAt.IsZero() }

func (f Firing) Withdrawing() bool { return f.state.WithdrawnBy != "" }

// Captured returns the work a firing can still dispatch.
func (f Firing) Captured() (Capture, bool) {
	if f.state.Capture == nil {
		return Capture{}, false
	}
	return *f.state.Capture, true
}

// Result returns the Run, the refusal that prevented it, or ErrPending.
func (f Firing) Result() (RunReference, error) {
	switch {
	case f.state.Run != nil:
		return *f.state.Run, nil
	case f.state.Refusal != nil:
		return RunReference{}, f.state.Refusal.Refusal()
	default:
		return RunReference{}, ErrPending
	}
}

func (f Firing) Start(run RunReference) (Firing, error) { return f.end(&run, nil) }

func (f Firing) Refuse(problem protocol.FailureData) (Firing, error) { return f.end(nil, &problem) }

func (f Firing) end(run *RunReference, refusal *protocol.FailureData) (Firing, error) {
	if f.state.Capture == nil && (run == nil || !f.Withdrawing()) {
		return Firing{}, errors.New("schedule: the firing cannot accept this outcome")
	}
	f.state.Capture, f.state.WithdrawnBy = nil, ""
	f.state.Run, f.state.Refusal = run, refusal
	return RestoreFiring(f.state)
}

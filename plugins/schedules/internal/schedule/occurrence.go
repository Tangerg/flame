package schedule

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/exactint"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type OccurrenceSnapshot struct {
	ScheduleID string
	Execution  ExecutionSnapshot
	DueAt      time.Time
	FiredAt    time.Time
	Scope      string
	Invocation framecall.Invocation
}

type OccurrenceKey struct {
	scheduleID scheduleIdentity
	dueAt      time.Time
}

func (k OccurrenceKey) ScheduleID() string { return k.scheduleID.String() }
func (k OccurrenceKey) DueAt() time.Time   { return k.dueAt }

type Occurrence struct {
	runCapture
	key OccurrenceKey
}

type Claim struct {
	occurrence       Occurrence
	expectedRevision exactint.Counter
	state            Schedule
}

func (s Schedule) Claim(firedAt time.Time, invocation framecall.Invocation, scope string) (Claim, error) {
	if !s.Enabled() {
		return Claim{}, errors.New("schedule: only an enabled due schedule can form an occurrence")
	}
	firedAt = canonicalTime(firedAt)
	occurrence := Occurrence{
		runCapture: runCapture{execution: s.execution(), firedAt: firedAt, invocation: invocation, scope: scope},
		key:        OccurrenceKey{scheduleID: s.id, dueAt: s.nextRunAt},
	}
	if err := occurrence.validate(); err != nil {
		return Claim{}, err
	}
	state, err := s.advanceRevision()
	if err != nil {
		return Claim{}, err
	}
	if err := state.reschedule(true, firedAt); err != nil {
		return Claim{}, err
	}
	return Claim{occurrence: occurrence, expectedRevision: s.revision, state: state}, nil
}

func (o Occurrence) validate() error {
	if err := o.validateCapture(); err != nil {
		return err
	}
	if o.key.dueAt.IsZero() {
		return errors.New("schedule: occurrence due time is required")
	}
	if o.firedAt.Before(o.key.dueAt) {
		return errors.New("schedule: occurrence fired before it was due")
	}
	return nil
}

func (c Claim) Validate() error {
	if c.expectedRevision.IsZero() {
		return ErrRevisionRequired
	}
	return nil
}

func RestoreOccurrence(snapshot OccurrenceSnapshot) (Occurrence, error) {
	scheduleID, err := parseScheduleID(snapshot.ScheduleID)
	if err != nil {
		return Occurrence{}, err
	}
	execution, err := restoreExecution(snapshot.Execution)
	if err != nil {
		return Occurrence{}, err
	}
	value := Occurrence{
		runCapture: runCapture{
			execution: execution, firedAt: canonicalTime(snapshot.FiredAt),
			invocation: snapshot.Invocation, scope: snapshot.Scope,
		},
		key: OccurrenceKey{scheduleID: scheduleID, dueAt: canonicalTime(snapshot.DueAt)},
	}
	if err := value.validate(); err != nil {
		return Occurrence{}, err
	}
	return value, nil
}

func (o Occurrence) Snapshot() OccurrenceSnapshot {
	return OccurrenceSnapshot{
		ScheduleID: o.ScheduleID(), Execution: o.execution.snapshot(),
		DueAt: o.key.dueAt, FiredAt: o.firedAt,

		Invocation: o.invocation, Scope: o.scope,
	}
}

func (o Occurrence) EventVersion() string {
	return fmt.Sprintf("%s:%d", o.ScheduleID(), o.key.dueAt.UnixMilli())
}

func (o Occurrence) Key() OccurrenceKey { return o.key }
func (o Occurrence) ScheduleID() string { return o.key.ScheduleID() }

func (c Claim) Occurrence() Occurrence { return c.occurrence }

func (c Claim) ExpectedRevision() uint64 { return c.expectedRevision.Value() }

func (c Claim) State() Schedule { return c.state }

const MaximumDispatchBatch = 32

package schedule

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/exactint"
	flameidentity "github.com/Tangerg/flame/packages/go-sdk/identity"
	framecall "github.com/Tangerg/frame/call"
)

type OccurrenceSnapshot struct {
	ID         string
	Execution  ExecutionSnapshot
	FiredAt    time.Time
	NextRunAt  time.Time
	SessionID  flameidentity.SessionID
	RunID      flameidentity.RunID
	Invocation framecall.Invocation
}

type Occurrence struct {
	runCapture
	id        occurrenceIdentity
	nextRunAt time.Time
}

type Claim struct {
	occurrence       Occurrence
	expectedRevision exactint.Counter
	state            Schedule
}

// Stable Session/Run identities are chosen before persistence so retry cannot open a second Run.
func (s Schedule) Claim(sessionID flameidentity.SessionID, runID flameidentity.RunID, firedAt time.Time, invocation framecall.Invocation) (Claim, error) {
	if !s.Enabled() {
		return Claim{}, errors.New("schedule: only an enabled due schedule can form an occurrence")
	}
	firedAt = canonicalTime(firedAt)
	if firedAt.IsZero() {
		return Claim{}, errors.New("schedule: occurrence firing time is required")
	}
	nextRunAt, err := s.recurrence.next(firedAt)
	if err != nil {
		return Claim{}, err
	}
	occurrenceID, err := newOccurrenceIdentity(s.id, s.nextRunAt)
	if err != nil {
		return Claim{}, err
	}
	occurrence := Occurrence{
		runCapture: runCapture{execution: s.execution(), firedAt: firedAt, sessionID: sessionID, runID: runID, invocation: invocation},
		id:         occurrenceID, nextRunAt: nextRunAt,
	}
	if err := occurrence.validate(); err != nil {
		return Claim{}, err
	}
	state, err := s.advanceRevision()
	if err != nil {
		return Claim{}, err
	}
	state.nextRunAt = nextRunAt
	return Claim{occurrence: occurrence, expectedRevision: s.revision, state: state}, nil
}

func (o Occurrence) validate() error {
	if err := o.validateCapture(); err != nil {
		return err
	}
	dueAt := o.DueAt()
	if o.firedAt.Before(dueAt) {
		return errors.New("schedule: occurrence fired before it was due")
	}
	if !o.nextRunAt.After(o.firedAt) {
		return errors.New("schedule: occurrence next cursor must follow its history")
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
	occurrenceID, err := parseOccurrenceIdentity(snapshot.ID)
	if err != nil {
		return Occurrence{}, err
	}
	execution, err := restoreExecution(snapshot.Execution)
	if err != nil {
		return Occurrence{}, err
	}
	value := Occurrence{
		runCapture: runCapture{
			execution: execution, firedAt: canonicalTime(snapshot.FiredAt), sessionID: snapshot.SessionID,
			runID: snapshot.RunID, invocation: snapshot.Invocation,
		},
		id: occurrenceID, nextRunAt: canonicalTime(snapshot.NextRunAt),
	}
	if err := value.validate(); err != nil {
		return Occurrence{}, err
	}
	return value, nil
}

func (o Occurrence) Snapshot() OccurrenceSnapshot {
	return OccurrenceSnapshot{
		ID: o.id.String(), Execution: o.execution.snapshot(),
		FiredAt: o.firedAt, NextRunAt: o.nextRunAt,
		SessionID: o.sessionID, RunID: o.runID,
		Invocation: o.invocation,
	}
}

func (o Occurrence) EventVersion() string { return o.id.String() }
func (o Occurrence) ID() string           { return o.id.String() }
func (o Occurrence) ScheduleID() string   { return o.id.scheduleID.String() }
func (o Occurrence) DueAt() time.Time     { return time.UnixMilli(o.id.dueMillis).UTC() }

func (c Claim) Occurrence() Occurrence { return c.occurrence }

func (c Claim) ExpectedRevision() uint64 { return c.expectedRevision.Value() }

func (c Claim) State() Schedule { return c.state }

const MaximumDispatchBatch = 32

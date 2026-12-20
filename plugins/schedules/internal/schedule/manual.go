package schedule

import (
	"errors"
	"time"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type ManualRun struct {
	runCapture
	scheduleID scheduleIdentity
	commandID  string
}

func (s Schedule) ManualRun(commandID string, firedAt time.Time, invocation framecall.Invocation, scope string) (ManualRun, error) {
	firedAt = canonicalTime(firedAt)
	if firedAt.Before(s.createdAt) {
		return ManualRun{}, errRunBeforeCreation
	}
	return newManualRun(s.id, commandID, runCapture{
		execution: s.execution(), firedAt: firedAt, invocation: invocation, scope: scope,
	})
}

func newManualRun(id scheduleIdentity, commandID string, capture runCapture) (ManualRun, error) {
	if err := id.validate(); err != nil {
		return ManualRun{}, err
	}
	if commandID == "" {
		return ManualRun{}, errors.New("schedule: manual command identity is required")
	}
	if err := capture.validateCapture(); err != nil {
		return ManualRun{}, err
	}
	return ManualRun{runCapture: capture, scheduleID: id, commandID: commandID}, nil
}

func (m ManualRun) ScheduleID() string   { return m.scheduleID.String() }
func (m ManualRun) CommandID() string    { return m.commandID }
func (m ManualRun) EventVersion() string { return m.commandID }

type ManualSnapshot struct {
	ScheduleID string               `json:"scheduleId"`
	Execution  ExecutionSnapshot    `json:"execution"`
	FiredAt    time.Time            `json:"firedAt"`
	Scope      string               `json:"scope"`
	Invocation framecall.Invocation `json:"invocation"`
	CommandID  string               `json:"commandId"`
}

func (m ManualRun) Snapshot() ManualSnapshot {
	return ManualSnapshot{
		ScheduleID: m.ScheduleID(), Execution: m.execution.snapshot(),
		FiredAt: m.firedAt, Invocation: m.invocation, Scope: m.scope, CommandID: m.commandID,
	}
}

func RestoreManual(snapshot ManualSnapshot) (ManualRun, error) {
	id, err := parseScheduleID(snapshot.ScheduleID)
	if err != nil {
		return ManualRun{}, err
	}
	execution, err := restoreExecution(snapshot.Execution)
	if err != nil {
		return ManualRun{}, err
	}
	return newManualRun(id, snapshot.CommandID, runCapture{
		execution: execution, firedAt: canonicalTime(snapshot.FiredAt),
		invocation: snapshot.Invocation, scope: snapshot.Scope,
	})
}

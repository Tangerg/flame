package schedule

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type ManualRun struct {
	runCapture
	scheduleID scheduleIdentity
	commandID  string
}

func (s Schedule) ManualRun(commandID string, sessionID identity.SessionID, runID identity.RunID, firedAt time.Time, invocation framecall.Invocation) (ManualRun, error) {
	firedAt = canonicalTime(firedAt)
	if firedAt.Before(s.createdAt) {
		return ManualRun{}, errRunBeforeCreation
	}
	return newManualRun(s.id, commandID, runCapture{
		execution: s.execution(), firedAt: firedAt, sessionID: sessionID, runID: runID, invocation: invocation,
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
	SessionID  identity.SessionID   `json:"sessionId"`
	FiredAt    time.Time            `json:"firedAt"`
	Invocation framecall.Invocation `json:"invocation"`
	CommandID  string               `json:"commandId"`
}

func (m ManualRun) Snapshot() ManualSnapshot {
	return ManualSnapshot{
		ScheduleID: m.ScheduleID(), Execution: m.execution.snapshot(), SessionID: m.sessionID,
		FiredAt: m.firedAt, Invocation: m.invocation, CommandID: m.commandID,
	}
}

func RestoreManual(runID identity.RunID, snapshot ManualSnapshot) (ManualRun, error) {
	id, err := parseScheduleID(snapshot.ScheduleID)
	if err != nil {
		return ManualRun{}, err
	}
	execution, err := restoreExecution(snapshot.Execution)
	if err != nil {
		return ManualRun{}, err
	}
	return newManualRun(id, snapshot.CommandID, runCapture{
		execution: execution, firedAt: canonicalTime(snapshot.FiredAt), sessionID: snapshot.SessionID,
		runID: runID, invocation: snapshot.Invocation,
	})
}

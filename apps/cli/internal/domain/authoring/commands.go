package authoring

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type SteerTarget struct {
	CommandID CommandID
	RunID     string
	HistoryID string
	Condition string
}

type SteerDraft struct {
	SteerTarget
	Message Message
}

type SteerRun struct {
	SteerTarget
	SessionID string
	Input     []protocol.InputBlock
}

type RunStartParameters struct {
	CommandID CommandID       `json:"commandId"`
	SessionID string          `json:"sessionId"`
	Opening   *SessionOpening `json:"opening,omitzero"`
	Options   RunOptions      `json:"options"`
}

type RunDraft struct {
	RunStartParameters
	Message Message `json:"message"`
}

type StartRun struct {
	CommandID CommandID
	Target    protocol.StartTarget
	Options   RunOptions
	Input     []protocol.InputBlock
}

type SessionOpening struct {
	DraftID   CommandID `json:"draftId"`
	Workspace string    `json:"workspace,omitzero"`
}

func (s RunStartParameters) QueueKey() string {
	if s.Opening != nil {
		return string(s.Opening.DraftID)
	}
	return s.SessionID
}

func (s RunStartParameters) validate() error {
	var problems []error
	if s.CommandID != "" {
		if err := s.CommandID.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if s.Opening == nil {
		if err := protocol.ValidateSessionID(s.SessionID); err != nil {
			problems = append(problems, err)
		}
	} else {
		if s.SessionID != "" {
			problems = append(problems, errors.New("new session draft specifies a session id"))
		}
		if err := s.Opening.DraftID.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if err := s.Options.Validate(); err != nil {
		problems = append(problems, err)
	}
	return errors.Join(problems...)
}

func (s RunDraft) Validate() error {
	return errors.Join(s.RunStartParameters.validate(), s.Message.ValidateForSend())
}

func (s StartRun) Validate() error {
	if len(s.Input) == 0 {
		return errors.New("start run: input is empty")
	}
	return errors.Join(s.CommandID.Validate(), s.Options.Validate(), protocol.ValidateWireTree(s.Target))
}

func (s SteerTarget) validate() error {
	var problems []error
	if s.CommandID != "" {
		if err := s.CommandID.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if err := protocol.ValidateRunID(s.RunID); err != nil {
		problems = append(problems, err)
	}
	if s.HistoryID == "" || s.Condition == "" {
		problems = append(problems, errors.New("observed history and steering condition are required"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("steer run: %w", err)
	}
	return nil
}

func (s SteerDraft) Validate() error {
	return errors.Join(s.SteerTarget.validate(), s.Message.ValidateForSend())
}

func (s SteerDraft) Clone() SteerDraft {
	s.Message = s.Message.Clone()
	return s
}

func (s SteerRun) Validate() error {
	if len(s.Input) == 0 {
		return errors.New("steer run: input is empty")
	}
	return errors.Join(protocol.ValidateSessionID(s.SessionID), s.SteerTarget.validate())
}

func (s RunStartParameters) Clone() RunStartParameters {
	if s.Opening != nil {
		s.Opening = new(*s.Opening)
	}
	s.Options = s.Options.Clone()
	return s
}

func (s RunDraft) Clone() RunDraft {
	return RunDraft{RunStartParameters: s.RunStartParameters.Clone(), Message: s.Message.Clone()}
}

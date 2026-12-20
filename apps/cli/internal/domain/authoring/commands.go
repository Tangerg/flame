package authoring

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"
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
	RunStartParameters
	Input []protocol.InputBlock
}

type SessionOpening struct {
	RunID     identity.RunID `json:"runId"`
	Workspace string         `json:"workspace,omitzero"`
}

func NewSessionStart(workspace string) (RunStartParameters, error) {
	sessionID, err := identity.NewSession(rand.Text())
	if err != nil {
		return RunStartParameters{}, err
	}
	runID, err := identity.NewRun(rand.Text())
	if err != nil {
		return RunStartParameters{}, err
	}
	return RunStartParameters{
		SessionID: sessionID.String(),
		Opening:   &SessionOpening{RunID: runID, Workspace: workspace},
	}, nil
}

func (s RunStartParameters) MatchesRunID(runID string) bool {
	return s.Opening == nil || s.Opening.RunID.String() == runID
}

func (s RunStartParameters) validate() error {
	var problems []error
	if s.CommandID != "" {
		if err := s.CommandID.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if err := protocol.ValidateSessionID(s.SessionID); err != nil {
		problems = append(problems, err)
	}
	if s.Opening != nil {
		if err := s.Opening.RunID.Validate(); err != nil {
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
	return s.RunStartParameters.validate()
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

func (s StartRun) Clone() StartRun {
	return StartRun{RunStartParameters: s.RunStartParameters.Clone(), Input: slices.Clone(s.Input)}
}

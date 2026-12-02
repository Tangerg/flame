package authoring

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type SteerRun struct {
	CommandID CommandID
	RunID     string
	SegmentID string
	Message   Message
	Input     []protocol.ContentBlock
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
	Input []protocol.ContentBlock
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

func (s SteerRun) Validate() error {
	var problems []error
	if s.CommandID != "" {
		if err := s.CommandID.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if err := protocol.ValidateRunID(s.RunID); err != nil {
		problems = append(problems, err)
	}
	if err := protocol.ValidateSegmentID(s.SegmentID); err != nil {
		problems = append(problems, err)
	}
	if err := s.Message.ValidateForSend(); err != nil {
		problems = append(problems, err)
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("steer run: %w", err)
	}
	return nil
}

func (s SteerRun) Clone() SteerRun {
	s.Message = s.Message.Clone()
	s.Input = slices.Clone(s.Input)
	return s
}

func (s SteerRun) Equal(other SteerRun) bool {
	return s.CommandID == other.CommandID && s.RunID == other.RunID &&
		s.SegmentID == other.SegmentID && s.Message.Equal(other.Message) && slices.EqualFunc(s.Input, other.Input, protocol.ContentBlock.Equal)
}

func (s RunStartParameters) clone() RunStartParameters {
	if s.Opening != nil {
		s.Opening = new(*s.Opening)
	}
	s.Options = s.Options.Clone()
	return s
}

func (s RunDraft) Clone() RunDraft {
	return RunDraft{RunStartParameters: s.RunStartParameters.clone(), Message: s.Message.Clone()}
}

func (s StartRun) Clone() StartRun {
	return StartRun{RunStartParameters: s.RunStartParameters.clone(), Input: slices.Clone(s.Input)}
}

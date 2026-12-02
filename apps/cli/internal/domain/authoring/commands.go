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

type StartRun struct {
	CommandID CommandID               `json:"commandId"`
	SessionID string                  `json:"sessionId"`
	Opening   *SessionOpening         `json:"opening,omitzero"`
	Message   Message                 `json:"message"`
	Options   RunOptions              `json:"options"`
	Input     []protocol.ContentBlock `json:"-"`
}

type SessionOpening struct {
	RunID     identity.RunID `json:"runId"`
	Workspace string         `json:"workspace,omitzero"`
}

func NewSessionStart(workspace string, message Message) (StartRun, error) {
	sessionID, err := identity.NewSession(rand.Text())
	if err != nil {
		return StartRun{}, err
	}
	runID, err := identity.NewRun(rand.Text())
	if err != nil {
		return StartRun{}, err
	}
	return StartRun{
		SessionID: sessionID.String(), Message: message,
		Opening: &SessionOpening{RunID: runID, Workspace: workspace},
	}, nil
}

func (s StartRun) MatchesRunID(runID string) bool {
	return s.Opening == nil || s.Opening.RunID.String() == runID
}

func (s StartRun) Validate() error {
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
	if err := s.Message.ValidateForSend(); err != nil {
		problems = append(problems, err)
	}
	if err := s.Options.Validate(); err != nil {
		problems = append(problems, err)
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("start run: %w", err)
	}
	return nil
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

func (s StartRun) Clone() StartRun {
	if s.Opening != nil {
		s.Opening = new(*s.Opening)
	}
	s.Message = s.Message.Clone()
	s.Options = s.Options.Clone()
	s.Input = slices.Clone(s.Input)
	return s
}

func (s StartRun) Equal(other StartRun) bool {
	if s.CommandID != other.CommandID || s.SessionID != other.SessionID ||
		!s.Message.Equal(other.Message) || !s.Options.Equal(other.Options) || !slices.EqualFunc(s.Input, other.Input, protocol.ContentBlock.Equal) {
		return false
	}
	if s.Opening == nil || other.Opening == nil {
		return s.Opening == other.Opening
	}
	return *s.Opening == *other.Opening
}

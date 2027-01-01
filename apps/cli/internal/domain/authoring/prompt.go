package authoring

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// PromptID names a prompt from the moment it waits until its Run exists.
type PromptID string

// Prompt is a message that is going to start a Run.
type Prompt struct {
	ID PromptID `json:"id"`
	// Opening is set when the prompt opens a new session.
	Opening *SessionOpening `json:"opening,omitzero"`
	Message Message         `json:"message"`
	Options RunOptions      `json:"options"`
	// Uploaded follows the prompt across attempts. The paths in Message
	// belong to the author if the prompt goes back to the editor.
	Uploaded []protocol.InputBlock `json:"uploaded,omitempty"`
}

// SessionOpening asks for a new session.
type SessionOpening struct {
	// Workspace is empty for the workspace that the Runtime opens by itself.
	Workspace string `json:"workspace"`
}

// Destination is either an existing session or a new one.
type Destination struct {
	SessionID string
	Opening   *SessionOpening
}

type StartRun struct {
	Target  protocol.StartTarget
	Options RunOptions
	Input   []protocol.InputBlock
}

// SteerTarget is a Run that takes a message while it works.
type SteerTarget struct {
	SessionID string `json:"sessionId"`
	HistoryID string `json:"historyId"`
	RunID     string `json:"runId"`
	Condition string `json:"condition"`
}

type SteerRun struct {
	SteerTarget
	Input []protocol.InputBlock
}

func (p Prompt) NeedsUpload() bool {
	return len(p.Message.Attachments) != 0 && len(p.Uploaded) == 0
}

func (p Prompt) Validate() error {
	if p.ID == "" {
		return errors.New("prompt has no identity")
	}
	var uploaded error
	if len(p.Uploaded) > 0 {
		uploaded = p.Message.ValidateInput(p.Uploaded)
	}
	return errors.Join(p.Message.ValidateForSend(), p.Options.Validate(), uploaded)
}

func (s StartRun) Validate() error {
	if len(s.Input) == 0 {
		return errors.New("start run: input is empty")
	}
	return errors.Join(s.Options.Validate(), protocol.ValidateWireTree(s.Target))
}

func (s SteerTarget) Validate() error {
	problems := []error{identity.ValidateSession(s.SessionID), identity.ValidateRun(s.RunID)}
	if s.HistoryID == "" || s.Condition == "" {
		problems = append(problems, errors.New("observed history and steering condition are required"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("steer run: %w", err)
	}
	return nil
}

func (s SteerRun) Validate() error {
	if len(s.Input) == 0 {
		return errors.New("steer run: input is empty")
	}
	return s.SteerTarget.Validate()
}

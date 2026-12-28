package runs

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var ErrExecutorCheckpointNotFound = errors.New("executor checkpoint not found")

var ErrInvalidExecutorCheckpoint = errors.New("invalid executor checkpoint")

// ExecutionScope keeps the Session's binding. Only isolated Runs have a
// separate directory for their files and commands.
type ExecutionScope struct {
	SessionID         identity.SessionID
	Workspace         session.Workspace
	IsolatedCopy      session.Workspace
	Project           identity.ProjectID
	GoalIncarnationID goalref.IncarnationID
}

func (e ExecutionScope) Directory() session.Workspace {
	if !e.IsolatedCopy.Empty() {
		return e.IsolatedCopy
	}
	return e.Workspace
}

type ExecutorCheckpoint struct {
	// Plugins are the releases that the execution was given.
	Plugins      []plugin.Dependency
	RootMemberID string
	SessionID    identity.SessionID
	Payload      []byte
	BuildID      string
}

func (e ExecutorCheckpoint) Clone() ExecutorCheckpoint {
	e.Plugins = slices.Clone(e.Plugins)
	e.Payload = append([]byte(nil), e.Payload...)
	return e
}

func (e ExecutorCheckpoint) Validate() error {
	if err := plugin.ValidateDependencies(e.Plugins); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidExecutorCheckpoint, err)
	}
	if err := ValidateMember(e.RootMemberID); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidExecutorCheckpoint, err)
	}
	if len(e.Payload) == 0 {
		return fmt.Errorf("%w: payload is empty", ErrInvalidExecutorCheckpoint)
	}
	if _, err := ParseBuild(e.BuildID); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidExecutorCheckpoint, err)
	}
	if err := e.SessionID.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidExecutorCheckpoint, err)
	}
	return nil
}

func (e ExecutorCheckpoint) ValidateOwnership(rootMemberID string, sessionID identity.SessionID) error {
	if err := e.Validate(); err != nil {
		return err
	}
	if err := ValidateMember(rootMemberID); err != nil {
		return fmt.Errorf("%w: expected %w", ErrInvalidExecutorCheckpoint, err)
	}
	if err := sessionID.Validate(); err != nil {
		return fmt.Errorf("%w: expected %w", ErrInvalidExecutorCheckpoint, err)
	}
	if e.RootMemberID != rootMemberID {
		return fmt.Errorf(
			"%w: root member ID %q does not match owner %q",
			ErrInvalidExecutorCheckpoint,
			e.RootMemberID,
			rootMemberID,
		)
	}
	if e.SessionID != sessionID {
		return fmt.Errorf(
			"%w: session ID %q does not match owner %q",
			ErrInvalidExecutorCheckpoint,
			e.SessionID,
			sessionID,
		)
	}
	return nil
}

func (e ExecutorCheckpoint) Equal(other ExecutorCheckpoint) bool {
	return e.RootMemberID == other.RootMemberID && e.SessionID == other.SessionID &&
		e.BuildID == other.BuildID && bytes.Equal(e.Payload, other.Payload) &&
		slices.Equal(e.Plugins, other.Plugins)
}

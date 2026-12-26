package plugin

import (
	"context"
	"errors"
	"path/filepath"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"
)

// Execution is where a Run works. CWD follows it into an isolated worktree, and
// Workspace stays the Session's own directory.
type Execution struct {
	SessionID string `json:"sessionId"`
	CWD       string `json:"cwd"`
	Workspace string `json:"workspace"`
	Project   string `json:"project,omitzero"`
}

func (e Execution) Validate() error {
	if err := identity.ValidateSession(e.SessionID); err != nil {
		return err
	}
	for _, directory := range []string{e.CWD, e.Workspace} {
		if !filepath.IsAbs(directory) || !utf8.ValidString(directory) {
			return errors.New("plugin: an execution requires its working directory and workspace")
		}
	}
	_, err := identity.ParseOptionalProject(e.Project)
	return err
}

// WithExecution gives a model Tool the execution that calls it.
func WithExecution(ctx context.Context, execution Execution) (context.Context, error) {
	if err := execution.Validate(); err != nil {
		return nil, err
	}
	return context.WithValue(ctx, executionKey{}, execution), nil
}

func ExecutionFrom(ctx context.Context) (Execution, error) {
	execution, found := ctx.Value(executionKey{}).(Execution)
	if !found {
		return Execution{}, errors.New("plugin: the execution of a Tool call is required")
	}
	return execution, nil
}

type executionKey struct{}

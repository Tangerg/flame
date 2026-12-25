package plugin

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"
)

// ToolContext is where a Tool call runs. CWD follows the execution into an
// isolated worktree, and Workspace stays the Session's own directory.
type ToolContext struct {
	SessionID string `json:"sessionId"`
	CWD       string `json:"cwd"`
	Workspace string `json:"workspace"`
	Project   string `json:"project,omitzero"`
}

func (c ToolContext) Validate() error {
	if err := identity.ValidateSession(c.SessionID); err != nil {
		return err
	}
	for _, directory := range []string{c.CWD, c.Workspace} {
		if strings.TrimSpace(directory) == "" || !utf8.ValidString(directory) {
			return errors.New("plugin: a Tool call requires its working directory and workspace")
		}
	}
	_, err := identity.ParseOptionalProject(c.Project)
	return err
}

func WithToolContext(ctx context.Context, captured ToolContext) (context.Context, error) {
	if err := captured.Validate(); err != nil {
		return nil, err
	}
	return context.WithValue(ctx, toolContextKey{}, captured), nil
}

func ToolContextFromContext(ctx context.Context) (ToolContext, error) {
	captured, ok := ctx.Value(toolContextKey{}).(ToolContext)
	if !ok {
		return ToolContext{}, errors.New("plugin: captured Tool context is required")
	}
	return captured, nil
}

type toolContextKey struct{}

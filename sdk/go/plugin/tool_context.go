package plugin

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"
)

// CWD follows execution, including an isolated worktree. A workspace grant
// identifies the original directory independently of that execution. Project
// is the captured Project identity when the Session belongs to one.
type ToolContext struct {
	SessionID      string `json:"sessionId"`
	CWD            string `json:"cwd"`
	WorkspaceCWD   string `json:"workspaceCwd,omitzero"`
	Project        string `json:"project,omitzero"`
	EmbeddingSpace string `json:"embeddingSpace,omitzero"`
}

func (c ToolContext) Validate() error {
	if err := identity.ValidateSession(c.SessionID); err != nil {
		return err
	}
	if strings.TrimSpace(c.CWD) == "" || !utf8.ValidString(c.CWD) || !utf8.ValidString(c.WorkspaceCWD) || !utf8.ValidString(c.EmbeddingSpace) {
		return errors.New("plugin: captured Tool workspace is required")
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

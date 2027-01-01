package execution

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Resolution must not execute a Tool or call a model. A successful resolution
// transfers manifest resource ownership to this execution, even if assembly later
// fails.
type interactionToolResolver interface {
	Manifest(ctx context.Context, group tool.Group, retained *toolset.Retained, restrictions *tool.Restrictions) (toolset.Manifest, error)
}

const (
	userRefusal = "tool call denied by user"
	hookRefusal = "denied by a PreToolUse hook"
)

func refusalReason(reason, fallback string) string {
	if trimmed := strings.TrimSpace(reason); trimmed != "" {
		return trimmed
	}
	return fallback
}

// An isolated copy was never granted the project's hook trust, so hooks resolve
// from the Session's workspace.
type toolHookInput struct {
	runs.ExecutionScope
	ToolName    string
	Arguments   tool.Arguments
	Result      string
	FailureKind toolcontract.FailureKind
}

type toolHookDecision struct {
	reason          string
	arguments       *tool.Arguments
	requireApproval bool
}

func allowToolHook(requireApproval bool, arguments *tool.Arguments) toolHookDecision {
	if arguments != nil {
		arguments = new(*arguments)
	}
	return toolHookDecision{arguments: arguments, requireApproval: requireApproval}
}

func denyToolHook(reason string) toolHookDecision {
	return toolHookDecision{reason: refusalReason(reason, hookRefusal)}
}

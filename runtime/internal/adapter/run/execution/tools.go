package execution

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Resolution must not execute a Tool or call a model. A successful resolution
// transfers manifest resource ownership to this execution, even if assembly later
// fails.
type interactionToolResolver interface {
	Manifest(ctx context.Context, group tool.Group, retained *toolset.Retained, restrictions *tool.Restrictions) (toolset.Manifest, error)
}

type interactionToolInterpreter interface {
	SafetyClass(ref tool.Ref) tool.SafetyClass
	UsesStandardPolicy(ref tool.Ref) bool
	ShellCommand(ref tool.Ref, arguments string) string
	ProjectOutcome(ctx context.Context, sessionID identity.SessionID, ref tool.Ref, succeeded bool) (runs.ExecutionFact, error)
}

type interactionToolPresenter interface {
	Present(ref tool.Ref, result tool.Result) (tool.Result, string)
}

type ToolAuthorizationRequest struct {
	SessionID identity.SessionID
	// A rule keyed by an isolated Run's scratch copy would never match the project
	// again.
	WorkspaceCWD           string
	CallID                 string
	Tool                   tool.Ref
	Title                  string
	QualifiedName          bool
	SourceFingerprint      framevalue.Digest
	InputSchema            string
	Arguments              tool.Arguments
	SafetyClass            tool.SafetyClass
	FileMutation           tool.FileMutationScope
	ShellCommand           string
	RequireApproval        bool
	ScriptRequiresApproval bool
}

// ToolApprovalScope names a Tool without a call, for a script that declares it.
type ToolApprovalScope struct {
	SessionID         identity.SessionID
	WorkspaceCWD      string
	Tool              tool.Ref
	SourceFingerprint framevalue.Digest
	SafetyClass       tool.SafetyClass
}

type ToolAuthorizationDecision struct {
	reason   string
	approval *runs.ApprovalPrompt
}

func allowTool() ToolAuthorizationDecision { return ToolAuthorizationDecision{} }

func denyTool(reason string) ToolAuthorizationDecision {
	return ToolAuthorizationDecision{reason: refusalReason(reason, policyRefusal)}
}

func askToolApproval(prompt runs.ApprovalPrompt) (ToolAuthorizationDecision, error) {
	if err := prompt.Validate(); err != nil {
		return ToolAuthorizationDecision{}, fmt.Errorf("execution: invalid Tool approval plan: %w", err)
	}
	return ToolAuthorizationDecision{approval: &prompt}, nil
}

func validateToolApprovalPrompt(request ToolAuthorizationRequest, prompt runs.ApprovalPrompt) error {
	if err := validateToolAuthorizationRequest(request); err != nil {
		return err
	}
	if err := prompt.Validate(); err != nil {
		return err
	}
	if prompt.CallID != request.CallID || prompt.Tool != request.Tool || prompt.QualifiedName != request.QualifiedName || prompt.SourceFingerprint != request.SourceFingerprint ||
		prompt.InputSchema != request.InputSchema || prompt.Arguments != request.Arguments.Canonical() || prompt.SafetyClass != request.SafetyClass {
		return errors.New("execution: Tool approval prompt differs from its invocation")
	}
	return nil
}

const (
	policyRefusal = "denied by Tool policy"
	userRefusal   = "tool call denied by user"
	hookRefusal   = "denied by a PreToolUse hook"
)

func refusalReason(reason, fallback string) string {
	if trimmed := strings.TrimSpace(reason); trimmed != "" {
		return trimmed
	}
	return fallback
}

// Implementations must be safe for concurrent calls from one Tool batch. Errors
// are host failures and cannot supply a Tool result.
type interactionToolAuthorizer interface {
	AuthorizeTool(ctx context.Context, request ToolAuthorizationRequest) (ToolAuthorizationDecision, error)
	AsksForTool(ctx context.Context, scope ToolApprovalScope) (bool, error)
}

type InteractionToolHookInput struct {
	SessionID identity.SessionID
	// An isolated copy was never granted the project's hook trust, so hooks resolve
	// from WorkspaceCWD.
	CWD          string
	WorkspaceCWD string
	ToolName     string
	Arguments    tool.Arguments
	Result       string
	FailureKind  toolcontract.FailureKind
}

type InteractionToolHookDecision struct {
	reason          string
	arguments       *tool.Arguments
	requireApproval bool
}

func allowToolHook(requireApproval bool, arguments *tool.Arguments) InteractionToolHookDecision {
	if arguments != nil {
		arguments = new(*arguments)
	}
	return InteractionToolHookDecision{arguments: arguments, requireApproval: requireApproval}
}

func denyToolHook(reason string) InteractionToolHookDecision {
	return InteractionToolHookDecision{reason: refusalReason(reason, hookRefusal)}
}

// PostToolUse is observational and cannot rewrite a completed result.
// Implementations must be safe for concurrent calls from one Tool batch.
type interactionToolHooks interface {
	BeforeToolUse(ctx context.Context, input InteractionToolHookInput) (InteractionToolHookDecision, error)
	AfterToolUse(ctx context.Context, input InteractionToolHookInput) error
}

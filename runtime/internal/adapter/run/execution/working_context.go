package execution

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/shell"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

const waitingHookReason = "interrupt"

type WorkingContextConfig struct {
	DistributionInstructions string
	Now                      func() time.Time
	Projects                 projectReader
	Plugins                  runContextPlugins
	Plan                     planReader
	ApprovalMode             func(context.Context, identity.SessionID) (approval.Mode, error)
	CallBudget               func(context.Context, identity.RunID) (modelcall.Budget, error)
	Goal                     goalReader
	Shells                   *shell.Registry
	Hooks                    workingContextHookResolver
}

type projectReader interface {
	Get(ctx context.Context, id identity.ProjectID) (project.Project, error)
}

type workingContextHookResolver interface {
	For(ctx context.Context, location session.Workspace) (*hooks.Bound, error)
}

type WorkingContextComposer struct {
	config WorkingContextConfig
}

func NewWorkingContextComposer(config WorkingContextConfig) (*WorkingContextComposer, error) {
	if config.Now == nil {
		return nil, errors.New("execution: working context clock is required")
	}
	if err := dependency.Require("execution: working context", dependency.Set{
		"project reader": config.Projects,
		"plugin context": config.Plugins,
		"plan reader":    config.Plan,
		"approval mode":  config.ApprovalMode,
		"call budget":    config.CallBudget,
		"goal reader":    config.Goal,
		"shell registry": config.Shells,
		"hook resolver":  config.Hooks,
	}); err != nil {
		return nil, err
	}
	return &WorkingContextComposer{config: config}, nil
}

func (w *WorkingContextComposer) ComposeWorkingContext(
	ctx context.Context,
	input runs.WorkingContextInput,
) (runs.WorkingContext, error) {
	if err := input.SessionID.Validate(); err != nil {
		return runs.WorkingContext{}, fmt.Errorf("execution: working context: %w", err)
	}
	injected, err := w.promptHookText(ctx, input)
	if err != nil {
		return runs.WorkingContext{}, err
	}
	contributed, err := w.config.Plugins.ContributeRunContext(ctx, input.ExecutionScope, input.Prompt.Text)
	if err != nil {
		return runs.WorkingContext{}, err
	}
	instructions, err := w.instructions(ctx, input.ExecutionScope, contributed)
	if err != nil {
		return runs.WorkingContext{}, err
	}
	message := input.Prompt.Message
	if injected != "" {
		message.Parts = slices.Insert(message.Parts, 0, chat.NewTextPart(conversation.HookContext(injected)))
	}
	for _, contribution := range contributed {
		if contribution.Relevant != "" {
			message.Parts = append(message.Parts, chat.NewTextPart(conversation.PluginContext(contribution.Plugin, contribution.Relevant)))
		}
	}
	return runs.WorkingContext{Instructions: instructions, Message: message}, nil
}

// promptHookText is what lifecycle hooks add to the message. A hook can also
// refuse it.
func (w *WorkingContextComposer) promptHookText(ctx context.Context, input runs.WorkingContextInput) (string, error) {
	bound, err := w.config.Hooks.For(ctx, input.Workspace)
	if err != nil {
		return "", fmt.Errorf("execution: resolve prompt lifecycle hooks: %w", err)
	}

	var events []hook.Input
	if input.FirstRun {
		events = append(events, hook.Input{
			Event: hook.SessionStart, SessionID: input.SessionID.String(),
		})
	}
	events = append(events, hook.Input{
		Event: hook.UserPromptSubmit, SessionID: input.SessionID.String(),
		Prompt: input.Prompt.Text,
	})
	var injected []string
	for _, event := range events {
		decision, err := bound.Run(ctx, input.Directory(), event)
		if err != nil {
			return "", err
		}
		switch decision.Verdict {
		case hook.CommandDeny:
			return "", refusedByHook(event.Event, decision)
		case hook.CommandAsk:
			reason := strings.TrimSpace("Approval is available for PreToolUse hooks. " + decision.Reason)
			return "", &runs.HookRefusalError{Event: event.Event, Reason: reason}
		}
		if text := strings.TrimSpace(decision.InjectContext); text != "" {
			injected = append(injected, text)
		}
	}
	return strings.Join(injected, "\n"), nil
}

func refusedByHook(event hook.Event, decision hook.CommandDecision) error {
	return &runs.HookRefusalError{Event: event, Reason: cmp.Or(strings.TrimSpace(decision.Reason), "blocked by a lifecycle hook")}
}

func (w *WorkingContextComposer) beforeToolUse(
	ctx context.Context,
	input toolHookInput,
) (toolHookDecision, error) {
	bound, err := w.config.Hooks.For(ctx, input.Workspace)
	if err != nil {
		return toolHookDecision{}, fmt.Errorf("execution: resolve pre-tool hooks: %w", err)
	}
	decision, err := bound.Run(ctx, input.Directory(), hook.Input{
		Event:     hook.PreToolUse,
		SessionID: input.SessionID.String(),
		Tool: &hook.ToolInput{
			Name:      input.ToolName,
			Arguments: input.Arguments.Canonical(),
		},
	})
	if err != nil {
		return toolHookDecision{}, err
	}
	if decision.Verdict == hook.CommandDeny {
		return denyToolHook(decision.Reason), nil
	}
	var rewrittenArguments *tool.Arguments
	if rewritten := strings.TrimSpace(decision.RewriteArguments); rewritten != "" {
		arguments, err := tool.ParseArguments(rewritten)
		if err != nil {
			return denyToolHook(fmt.Sprintf("invalid pre-Tool hook argument rewrite: %v", err)), nil
		}
		rewrittenArguments = &arguments
	}
	return allowToolHook(decision.Verdict == hook.CommandAsk, rewrittenArguments), nil
}

// PostToolUse observes a completed result and cannot rewrite it.
func (w *WorkingContextComposer) afterToolUse(
	ctx context.Context,
	input toolHookInput,
) error {
	bound, err := w.config.Hooks.For(ctx, input.Workspace)
	if err != nil {
		return fmt.Errorf("execution: resolve post-tool hooks: %w", err)
	}
	_, err = bound.Run(ctx, input.Directory(), hook.Input{
		Event:     hook.PostToolUse,
		SessionID: input.SessionID.String(),
		Tool: &hook.ToolInput{
			Name:      input.ToolName,
			Arguments: input.Arguments.Canonical(),
			Result:    input.Result,
		},
		Reason: string(input.FailureKind),
	})
	return err
}

func (w *WorkingContextComposer) AuthorizeCompaction(
	ctx context.Context,
	sessionID identity.SessionID, workspace session.Workspace,
) error {
	bound, err := w.config.Hooks.For(ctx, workspace)
	if err != nil {
		return fmt.Errorf("execution: resolve pre-compaction hooks: %w", err)
	}
	decision, err := bound.Run(ctx, workspace, hook.Input{
		Event: hook.PreCompact, SessionID: sessionID.String(),
	})
	if err != nil {
		return fmt.Errorf("execution: run pre-compaction hooks: %w", err)
	}
	if decision.Verdict == hook.CommandDeny {
		return refusedByHook(hook.PreCompact, decision)
	}
	return nil
}

func (w *WorkingContextComposer) NotifyWaiting(
	ctx context.Context,
	sessionID identity.SessionID, workspace session.Workspace,
) error {
	return w.runObserveOnlyHook(ctx, hook.Notification, sessionID, workspace, waitingHookReason)
}

func (w *WorkingContextComposer) NotifyStopped(
	ctx context.Context,
	sessionID identity.SessionID, workspace session.Workspace,
	outcome runoutcome.Kind,
) error {
	ctx, cancel := context.WithTimeout(ctx, auxiliaryOperationTimeout)
	defer cancel()
	return w.runObserveOnlyHook(ctx, hook.Stop, sessionID, workspace, string(outcome))
}

func (w *WorkingContextComposer) runObserveOnlyHook(
	ctx context.Context,
	event hook.Event,
	sessionID identity.SessionID, workspace session.Workspace, reason string,
) error {
	bound, err := w.config.Hooks.For(ctx, workspace)
	if err != nil {
		return fmt.Errorf("execution: resolve lifecycle notification hooks: %w", err)
	}
	_, err = bound.Run(ctx, workspace, hook.Input{
		Event: event, SessionID: sessionID.String(), Reason: reason,
	})
	return err
}

var _ runs.WorkingContextComposer = (*WorkingContextComposer)(nil)

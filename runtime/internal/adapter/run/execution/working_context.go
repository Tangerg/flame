package execution

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	apphooks "github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	hookdata "github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	corechat "github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

const waitingHookReason = "interrupt"

type WorkingContextConfig struct {
	DistributionInstructions string
	UserHome                 string
	Now                      func() time.Time
	Projects                 projectReader
	AgentMemory              agentMemoryReader
	Plan                     planReader
	ApprovalMode             func(context.Context, identity.SessionID) (approval.Mode, error)
	Goal                     goalReader
	Hooks                    workingContextHookResolver
}

type projectReader interface {
	Get(ctx context.Context, id identity.ProjectID) (project.Project, error)
}

type workingContextHookResolver interface {
	For(ctx context.Context, cwd string) (*apphooks.Bound, error)
}

type WorkingContextComposer struct {
	config WorkingContextConfig
}

func NewWorkingContextComposer(config WorkingContextConfig) (*WorkingContextComposer, error) {
	if !filepath.IsAbs(config.UserHome) {
		return nil, errors.New("execution: working context requires an absolute user home")
	}
	if config.Now == nil {
		return nil, errors.New("execution: working context clock is required")
	}
	for _, required := range []struct {
		name  string
		value any
	}{
		{"project reader", config.Projects},
		{"memory reader", config.AgentMemory},
		{"plan reader", config.Plan},
		{"approval mode", config.ApprovalMode},
		{"goal reader", config.Goal},
		{"hook resolver", config.Hooks},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("execution: working context %s is required", required.name)
		}
	}
	return &WorkingContextComposer{config: config}, nil
}

func (w *WorkingContextComposer) ComposeWorkingContext(
	ctx context.Context,
	input runs.WorkingContextInput,
) ([]corechat.Message, error) {
	if err := input.Session.ID().Validate(); err != nil {
		return nil, fmt.Errorf("execution: working context: %w", err)
	}
	if !filepath.IsAbs(input.CWD) {
		return nil, errors.New("execution: working context requires an absolute CWD")
	}
	if len(input.Seed) == 0 || input.Seed[len(input.Seed)-1].Role != corechat.RoleUser {
		return nil, errors.New("execution: working-context seed must end with the current user message")
	}
	seed := cloneChatMessages(input.Seed)
	for index := range seed {
		if err := seed[index].Validate(); err != nil {
			return nil, fmt.Errorf("execution: working-context seed message[%d]: %w", index, err)
		}
	}

	if err := w.applyPromptHooks(ctx, input, &seed[len(seed)-1]); err != nil {
		return nil, err
	}

	memory, err := w.config.AgentMemory.Context(ctx, MemoryTarget(input.Session.Project(), input.Session.Workspace().Path()), input.PromptText)
	if err != nil {
		return nil, fmt.Errorf("execution: load memory context: %w", err)
	}
	system, err := w.composeSystemMessage(ctx, input.CWD, input.Session.Project(), memory.Pinned)
	if err != nil {
		return nil, err
	}
	if sources := memory.Recalled.sources(contextSourceRecalledMemory); len(sources) > 0 {
		part := corechat.NewTextPart(FrameRuntimeContext(runtimeContextRecalledMemory, memory.Recalled.Text))
		if err := sources.attach(&part.Metadata, "recalled-memory part"); err != nil {
			return nil, err
		}
		seed[len(seed)-1].Parts = append(seed[len(seed)-1].Parts, part)
		recalledMemoryCounter().Add(ctx, int64(len(sources)))
	}
	contextMessages := make([]corechat.Message, 0, len(seed)+1)
	if system != nil {
		contextMessages = append(contextMessages, *system)
	}
	contextMessages = append(contextMessages, seed...)
	return contextMessages, nil
}

func (w *WorkingContextComposer) applyPromptHooks(
	ctx context.Context,
	input runs.WorkingContextInput,
	message *corechat.Message,
) (returned error) {
	bound, err := w.config.Hooks.For(ctx, input.Session.Workspace().Path())
	if err != nil {
		return fmt.Errorf("execution: resolve prompt lifecycle hooks: %w", err)
	}
	defer func() { returned = errors.Join(returned, bound.Close()) }()

	var events []hookdata.Input
	if input.FirstRun {
		events = append(events, hookdata.Input{
			Event: hookdata.SessionStart, SessionID: input.Session.ID().String(), CWD: input.CWD,
		})
	}
	events = append(events, hookdata.Input{
		Event: hookdata.UserPromptSubmit, SessionID: input.Session.ID().String(),
		CWD: input.CWD, Prompt: input.PromptText,
	})
	var injected []string
	var sources contextSources
	for _, event := range events {
		decision, err := bound.Run(ctx, event)
		if err != nil {
			return err
		}
		switch decision.Verdict {
		case hookdata.CommandDeny:
			return &runs.PromptRejectedError{Event: event.Event, Reason: cmp.Or(strings.TrimSpace(decision.Reason), "blocked by a lifecycle hook")}
		case hookdata.CommandAsk:
			reason := strings.TrimSpace("Approval is available for PreToolUse hooks. " + decision.Reason)
			return &runs.PromptRejectedError{Event: event.Event, Reason: reason}
		}
		if text := strings.TrimSpace(decision.InjectContext); text != "" {
			injected = append(injected, text)
			sources = append(sources, contextSourceLifecycleHook.source(string(event.Event)))
		}
	}
	if len(injected) == 0 {
		return nil
	}
	part := corechat.NewTextPart("<hook-context>\n" + strings.Join(injected, "\n") + "\n</hook-context>")
	if err := sources.attach(&part.Metadata, "hook context part"); err != nil {
		return err
	}
	message.Parts = append([]corechat.Part{part}, message.Parts...)
	return nil
}

func (w *WorkingContextComposer) BeforeToolUse(
	ctx context.Context,
	input InteractionToolHookInput,
) (_ InteractionToolHookDecision, returned error) {
	bound, err := w.config.Hooks.For(ctx, input.WorkspaceCWD)
	if err != nil {
		return InteractionToolHookDecision{}, fmt.Errorf("execution: resolve pre-Tool hooks: %w", err)
	}
	defer func() { returned = errors.Join(returned, bound.Close()) }()
	decision, err := bound.Run(ctx, hookdata.Input{
		Event:     hookdata.PreToolUse,
		SessionID: input.SessionID.String(),
		CWD:       input.CWD,
		Tool: &hookdata.ToolInput{
			Name:      input.ToolName,
			Arguments: input.Arguments.Canonical(),
		},
	})
	if err != nil {
		return InteractionToolHookDecision{}, err
	}
	if decision.Verdict == hookdata.CommandDeny {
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
	return allowToolHook(decision.Verdict == hookdata.CommandAsk, rewrittenArguments), nil
}

func (w *WorkingContextComposer) AfterToolUse(
	ctx context.Context,
	input InteractionToolHookInput,
) (returned error) {
	bound, err := w.config.Hooks.For(ctx, input.WorkspaceCWD)
	if err != nil {
		return fmt.Errorf("execution: resolve post-Tool hooks: %w", err)
	}
	defer func() { returned = errors.Join(returned, bound.Close()) }()
	reason := ""
	if input.CallError != nil {
		reason = input.CallError.Error()
	}
	_, err = bound.Run(ctx, hookdata.Input{
		Event:     hookdata.PostToolUse,
		SessionID: input.SessionID.String(),
		CWD:       input.CWD,
		Tool: &hookdata.ToolInput{
			Name:      input.ToolName,
			Arguments: input.Arguments.Canonical(),
			Result:    input.Result,
		},
		Reason: reason,
	})
	return err
}

func (w *WorkingContextComposer) BeforeCompaction(
	ctx context.Context,
	sessionID identity.SessionID, cwd string,
) (_ bool, returned error) {
	bound, err := w.config.Hooks.For(ctx, cwd)
	if err != nil {
		return false, fmt.Errorf("execution: resolve pre-compaction hooks: %w", err)
	}
	defer func() { returned = errors.Join(returned, bound.Close()) }()
	decision, err := bound.Run(ctx, hookdata.Input{
		Event: hookdata.PreCompact, SessionID: sessionID.String(), CWD: cwd,
	})
	return err == nil && decision.Verdict != hookdata.CommandDeny, err
}

func (w *WorkingContextComposer) NotifyWaiting(
	ctx context.Context,
	sessionID identity.SessionID, cwd string,
) error {
	return w.runObserveOnlyHook(ctx, hookdata.Notification, sessionID, cwd, waitingHookReason)
}

func (w *WorkingContextComposer) NotifyStopped(
	ctx context.Context,
	sessionID identity.SessionID, cwd string,
	outcome runoutcome.Kind,
) error {
	ctx, cancel := context.WithTimeout(ctx, auxiliaryOperationTimeout)
	defer cancel()
	return w.runObserveOnlyHook(ctx, hookdata.Stop, sessionID, cwd, string(outcome))
}

func (w *WorkingContextComposer) runObserveOnlyHook(
	ctx context.Context,
	event hookdata.Event,
	sessionID identity.SessionID, cwd, reason string,
) (returned error) {
	bound, err := w.config.Hooks.For(ctx, cwd)
	if err != nil {
		return fmt.Errorf("execution: resolve lifecycle notification hooks: %w", err)
	}
	defer func() { returned = errors.Join(returned, bound.Close()) }()
	_, err = bound.Run(ctx, hookdata.Input{
		Event: event, SessionID: sessionID.String(), CWD: cwd, Reason: reason,
	})
	return err
}

var (
	_ runs.WorkingContextComposer = (*WorkingContextComposer)(nil)
	_ interactionToolHooks        = (*WorkingContextComposer)(nil)
	_ compactionHook              = (*WorkingContextComposer)(nil)
)

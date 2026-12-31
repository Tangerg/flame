package execution

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/compaction"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	framehost "github.com/Tangerg/frame/runtime/host"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	"github.com/google/uuid"
)

const (
	interactionDefinitionName        = "flame.runtime.interaction"
	interactionDefinitionDescription = "Run one model-directed Flame interaction over a frozen working context."
	delegatedDefinitionDescription   = "Run one isolated delegated Flame interaction."
	interactionEventBuffer           = 64
	interactionReleaseReason         = "runtime released execution resources"
)

type InteractionChatResolver interface {
	ResolveChat(context.Context, flamemodel.Use, flamemodel.Selection, modelref.ChatOrigin) (modeladapter.Chat, error)
	// Pending names the plugin that a call to the model would have to wait for.
	Pending(context.Context, flamemodel.Selection) error
}

type executionJournal interface {
	runs.ExecutionTreeStore
	InputsForDispatch(ctx context.Context, rootRunID identity.RunID, order []identity.ItemID) ([]runs.AppliedUserInput, error)
	LoadCheckpoint(ctx context.Context, rootRunID identity.RunID) (runs.ExecutorCheckpoint, error)
}

type originalToolResults interface {
	ReachOriginalToolSource(ctx context.Context, called tool.Identity) error
	OriginalToolResult(ctx context.Context, called tool.Identity, callID string, arguments tool.Arguments) (*pluginsdk.ToolResult, error)
}

type InteractionExecutorConfig struct {
	Framework              framehost.Host
	Lifetime               context.Context
	ExecutionTrees         executionJournal
	OriginalToolResults    originalToolResults
	BuildID                string
	ChatResolver           InteractionChatResolver
	CallComposition        interactionCallComposition
	ToolResolver           interactionToolResolver
	ToolAuthorizer         interactionToolAuthorizer
	Compactor              *compaction.Compactor
	WorkingContexts        *WorkingContextComposer
	ToolResultOffloadBytes *int
}

type InteractionExecutor struct {
	lifetime context.Context
	config   InteractionExecutorConfig
	offload  toolResultOffloadPolicy
	buildID  runs.BuildID

	sessions     interactionSessions
	observations taskgroup.Group
}

func NewInteractionExecutor(config InteractionExecutorConfig) (*InteractionExecutor, error) {
	if !config.Framework.Valid() {
		return nil, errors.New("execution: plugin host is required")
	}
	if err := dependency.Require("execution: interaction", dependency.Set{
		"lifetime":                 config.Lifetime,
		"execution tree store":     config.ExecutionTrees,
		"chat resolver":            config.ChatResolver,
		"model composition":        config.CallComposition,
		"original tool results":    config.OriginalToolResults,
		"tool resolver":            config.ToolResolver,
		"tool authorizer":          config.ToolAuthorizer,
		"model-context compactor":  config.Compactor,
		"working context composer": config.WorkingContexts,
	}); err != nil {
		return nil, err
	}
	buildID, err := runs.ParseBuild(config.BuildID)
	if err != nil {
		return nil, fmt.Errorf("execution: interaction %w", err)
	}
	offload, err := newToolResultOffloadPolicy(config.ToolResultOffloadBytes)
	if err != nil {
		return nil, err
	}
	lifetime := config.Lifetime
	config.Lifetime = nil
	config.BuildID = ""
	return &InteractionExecutor{
		lifetime: lifetime, config: config, offload: offload,
		buildID:  buildID,
		sessions: newInteractionSessions(),
	}, nil
}

func (i *InteractionExecutor) acceptsBuild(raw string) bool {
	buildID, err := runs.ParseBuild(raw)
	return err == nil && buildID == i.buildID
}

func newExecutorRef(sessionID identity.SessionID) runs.ExecutorRef {
	return runs.ExecutorRef{SessionID: sessionID, ExecutorID: "exec_" + uuid.NewString()}
}

func (i *InteractionExecutor) BeginShutdown() {
	i.sessions.closeAdmission()
}

func (i *InteractionExecutor) AwaitShutdown(ctx context.Context) error {
	if ctx == nil {
		return errors.New("execution: interaction shutdown context is required")
	}
	i.BeginShutdown()
	if err := i.sessions.awaitAssembly(ctx); err != nil {
		return err
	}
	targets := i.sessions.snapshot()
	var failures []error
	for _, session := range targets {
		if err := session.release(ctx); err != nil {
			failures = append(failures, fmt.Errorf(
				"execution: release interaction %q: %w",
				session.ref.ExecutorID,
				err,
			))
			if ctx.Err() != nil {
				break
			}
			continue
		}
		i.sessions.remove(session)
	}
	if err := i.observations.Close(ctx); err != nil {
		failures = append(failures, fmt.Errorf("execution: stop interaction observations: %w", err))
	}
	return errors.Join(failures...)
}

func (i *InteractionExecutor) Observe(
	ctx context.Context,
	ref runs.ExecutorRef,
) (iter.Seq[runs.ExecutorEvent], error) {
	session, err := i.session(ref)
	if err != nil {
		return nil, err
	}
	detach, attached := session.state.attachObserver(ctx)
	if !attached {
		return nil, errors.New("execution: interaction execution already has an observer")
	}
	continuedTools, err := session.continuedDelegateTools()
	if err != nil {
		detach()
		return nil, err
	}
	stopDetach := context.AfterFunc(ctx, detach)
	return func(yield func(runs.ExecutorEvent) bool) {
		defer func() {
			stopDetach()
			detach()
		}()
		// The fresh Segment's reducer must know every continued Delegate before
		// it consumes buffered child results or new execution facts.
		for _, event := range continuedTools {
			if ctx.Err() != nil || !yield(event) {
				return
			}
		}
		for {
			select {
			case event, open := <-session.lifetime.events:
				if !open || !yield(event) {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}, nil
}

// The accepted Run uses the staged session lifecycle rather than the request
// context so a client disconnect cannot cancel durable execution.
func (i *InteractionExecutor) BeginRoot(_ context.Context, ref runs.ExecutorRef) error {
	session, err := i.session(ref)
	if err != nil {
		return err
	}
	if err := session.state.begin(interactionBoundaryInactive); err != nil {
		return err
	}
	process, err := session.engine.Start(
		runExecutionContext(session.lifetime.execution, session.start),
		session.state.deployments.root,
		scoperun.StartRequest[scoperun.Payload]{ID: session.start.Root().StartID(), Input: session.input},
	)
	if err != nil {
		session.finish()
		return fmt.Errorf("execution: start interaction: %w", err)
	}
	session.state.setProcess(process)
	session.startWorkers()
	return nil
}

func runExecutionContext(ctx context.Context, start runs.RootExecutionStart) context.Context {
	return executionctx.WithRunScope(ctx, start.ExecutionScope, run.Capabilities{
		ChildRuns:      start.ChildRunAdmissionEnabled,
		InterruptTypes: start.InterruptTypes,
	})
}

func (i *InteractionExecutor) Release(ctx context.Context, ref runs.ExecutorRef) error {
	session, err := i.sessions.lookup(ref)
	if err != nil {
		return err
	}
	if session == nil {
		return nil
	}

	if err := session.release(ctx); err != nil {
		return fmt.Errorf("execution: release interaction %q: %w", session.ref.ExecutorID, err)
	}
	i.sessions.remove(session)
	return nil
}

func (i *InteractionExecutor) RequestRootCancellation(
	ctx context.Context,
	ref runs.ExecutorRef,
	reason string,
) error {
	session, err := i.session(ref)
	if err != nil {
		return err
	}
	process := session.state.processHandle()
	if process == nil {
		return runs.ErrExecutorNotLive
	}
	if err := process.Cancel(ctx, stopCancellation(process.ID(), reason)); err != nil &&
		!errors.Is(err, scoperun.ErrProcessFinished) {
		// A completed Runtime may already have closed its local writer. Only a
		// committed Exit, never the writer's closed state, proves this is late.
		inspection, inspectErr := session.inspectCommittedTree(ctx)
		if inspectErr == nil {
			if root, found := inspection.Process(process.ID()); found && root.Status.Terminal() {
				return nil
			}
		}
		return fmt.Errorf("execution: submit interaction cancellation intent: %w", err)
	}
	return nil
}

func (i *InteractionExecutor) session(ref runs.ExecutorRef) (*interactionSession, error) {
	return i.sessions.require(ref)
}

func clonedOptions(options *chat.Options) chat.Options {
	if options == nil {
		return chat.Options{}
	}
	return options.Clone()
}

func executionOptions(selection flamemodel.Selection, options *chat.Options) chat.Options {
	cloned := clonedOptions(options)
	cloned.ReasoningEffort = chat.ReasoningEffort(selection.ReasoningEffort())
	return cloned
}

var (
	_ runs.RootExecutionStarter             = (*InteractionExecutor)(nil)
	_ runs.ExecutionObserver                = (*InteractionExecutor)(nil)
	_ runs.ExecutionReleaser                = (*InteractionExecutor)(nil)
	_ runs.RunningRootCancellationRequester = (*InteractionExecutor)(nil)
	_ runs.ExecutionContinuer               = (*InteractionExecutor)(nil)
	_ runs.RunningExecutionSteerer          = (*InteractionExecutor)(nil)
)

func delegatedExecutionOptions(start runs.RootExecutionStart) chat.Options {
	options := executionOptions(start.ModelSelection, start.Options)
	options.OutputFormat = nil
	options.Stop = nil
	return options
}

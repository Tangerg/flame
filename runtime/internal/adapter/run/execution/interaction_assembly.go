package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	otelagent "github.com/Tangerg/scope/otel/agent"
)

func (i *InteractionExecutor) StageRoot(
	ctx context.Context,
	start runs.RootExecutionStart,
	messages []chat.Message,
) (_ runs.StagedRoot, err error) {
	finishAssembly, err := i.sessions.beginAssembly()
	if err != nil {
		return runs.StagedRoot{}, err
	}
	defer finishAssembly()
	if err := start.SessionID.Validate(); err != nil {
		return runs.StagedRoot{}, fmt.Errorf("execution: interaction: %w", err)
	}
	if err := start.RunID.Validate(); err != nil {
		return runs.StagedRoot{}, fmt.Errorf("execution: interaction: %w", err)
	}
	if !start.Root().StartID().Valid() {
		return runs.StagedRoot{}, fmt.Errorf("%w: invalid Scope start identity", runs.ErrInvalidStart)
	}
	if err := start.Validate(messages); err != nil {
		return runs.StagedRoot{}, err
	}
	if start.Options != nil && start.Options.MaxOutputTokens != nil {
		selected, err := i.config.ChatResolver.ResolveChat(ctx, flamemodel.Interaction, start.ModelSelection, start.ChatOrigin)
		if err != nil {
			return runs.StagedRoot{}, fmt.Errorf("execution: resolve interaction chat: %w", err)
		}
		if _, err := selected.TokenLimits().InputCeiling(start.Options.MaxOutputTokens); err != nil {
			return runs.StagedRoot{}, fmt.Errorf("%w: %w", runs.ErrInvalidRunOptions, err)
		}
	}
	ref := newExecutorRef(start.SessionID)
	session, err := i.assembleInteraction(ctx, ref, start, nil)
	if err != nil {
		return runs.StagedRoot{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, i.discardInteraction(session))
		}
	}()
	session.openingIndex = len(messages) - 1
	messages = slices.Concat([]chat.Message{start.SystemMessage()}, messages)
	if err := session.state.deployments.toolGroups[tool.GroupRoot].manifest.RebindDisclosures(messages); err != nil {
		return runs.StagedRoot{}, fmt.Errorf("execution: interaction: %w", err)
	}
	input, err := scoperun.EncodePayload(interaction.Input{
		Messages: messages, Options: executionOptions(start.ModelSelection, start.Options),
	})
	if err != nil {
		return runs.StagedRoot{}, fmt.Errorf("execution: encode interaction input: %w", err)
	}
	if err := i.publishInteraction(ctx, session); err != nil {
		return runs.StagedRoot{}, err
	}
	return runs.StagedRoot{Ref: ref, Begin: func(context.Context) error {
		return i.beginRoot(ref, input)
	}}, nil
}

func (i *InteractionExecutor) assembleInteraction(
	ctx context.Context,
	ref runs.ExecutorRef,
	start runs.RootExecutionStart,
	checkpoint *interactionCheckpointState,
) (_ *interactionSession, err error) {
	telemetry, err := otelagent.NewObserver(otelagent.ObserverConfig{})
	if err != nil {
		return nil, fmt.Errorf("execution: observe interaction execution: %w", err)
	}
	composition, err := i.reachComposition(ctx, checkpoint)
	if err != nil {
		return nil, err
	}
	session := i.newSession(ref, start, telemetry)
	session.composition = composition
	i.sessions.own(session)
	defer func() {
		if err != nil {
			err = errors.Join(err, i.discardInteraction(session))
		}
	}()
	storeTelemetry, err := otelagent.NewMiddleware(otelagent.MiddlewareConfig{})
	if err != nil {
		return nil, fmt.Errorf("execution: observe interaction store: %w", err)
	}
	session.engine, err = scoperun.New(session.lifetime.execution, scoperun.Config{
		Store: storeTelemetry.Store(session), Build: scoperun.Build(i.buildID.String()),
		ProcessAdmitter: scoperun.ProcessAdmitterFunc(session.admitProcess),
		TreeLimits:      interactionTreeLimits(start),
	})
	if err != nil {
		return nil, fmt.Errorf("execution: build interaction runtime: %w", err)
	}
	deployments, err := i.buildInteractionDeployments(
		runExecutionContext(ctx, start), session, checkpoint,
	)
	if err != nil {
		return nil, err
	}
	// Release collection can already see the session while it is assembling.
	session.state.mu.Lock()
	session.state.deployments = deployments
	session.state.mu.Unlock()
	return session, nil
}

// restoreInteraction assembles the execution that a checkpoint describes.
func (i *InteractionExecutor) restoreInteraction(ctx context.Context, continuation runs.ExecutionContinuation, checkpoint *interactionCheckpointState) (*interactionSession, error) {
	// A cold resume must be able to load its provider before consuming the
	// answer. The next request still resolves its own release and connection.
	start := checkpoint.restoredStart(continuation)
	if _, err := i.config.ChatResolver.ResolveChat(ctx, flamemodel.Interaction, start.ModelSelection, start.ChatOrigin); err != nil {
		return nil, restorationError(err)
	}
	session, err := i.assembleInteraction(ctx, continuation.ExecutorRef(), start, checkpoint)
	return session, restorationError(err)
}

// restorationError tells an execution that can never go on, because what it was
// given changed, from one whose plugin or server cannot answer right now.
func restorationError(err error) error {
	_, disconnected := errors.AsType[*mcpserver.NotConnectedError](err)
	switch {
	case errors.Is(err, plugin.ErrStale), errors.Is(err, tool.ErrWithdrawn):
		return fmt.Errorf("%w: %w", runs.ErrExecutorStateLost, err)
	case errors.Is(err, plugin.ErrUnavailable), disconnected:
		return fmt.Errorf("%w: %w", runs.ErrOriginalSourcePending, err)
	default:
		return err
	}
}

func (i *InteractionExecutor) interactionConfiguration(
	session *interactionSession,
	group tool.Group,
	toolAuthority string,
	depth uint32,
) ([]byte, error) {
	configuration, err := scoperun.EncodePayload(struct {
		Provider        string                 `json:"provider"`
		Model           string                 `json:"model"`
		Group           tool.Group             `json:"group"`
		ToolAuthority   string                 `json:"toolAuthority,omitempty"`
		Depth           uint32                 `json:"depth"`
		DelegateOptions chat.Options           `json:"delegateOptions"`
		Instructions    string                 `json:"instructions"`
		Composition     interactionComposition `json:"composition"`
	}{
		Provider: session.start.ModelSelection.Provider(), Model: session.start.ModelSelection.Model(),
		Group: group, ToolAuthority: toolAuthority, Depth: depth,
		Instructions: session.start.Instructions, DelegateOptions: delegatedExecutionOptions(session.start),
		Composition: session.composition,
	})
	if err != nil {
		return nil, fmt.Errorf("execution: encode interaction configuration identity: %w", err)
	}
	return configuration.JSON(), nil
}

func (i *InteractionExecutor) discardInteraction(session *interactionSession) error {
	cleanupCtx, cancel := context.WithTimeout(
		context.WithoutCancel(session.lifetime.execution),
		executionCleanupTimeout,
	)
	defer cancel()
	if err := session.release(cleanupCtx); err != nil {
		return fmt.Errorf("execution: discard interaction %q: %w", session.ref.ExecutorID, err)
	}
	i.sessions.remove(session)
	return nil
}

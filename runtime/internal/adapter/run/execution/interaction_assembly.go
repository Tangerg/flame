package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	otelagent "github.com/Tangerg/scope/otel/agent"
	"github.com/samber/lo"
)

func (i *InteractionExecutor) StageRoot(
	ctx context.Context,
	start runs.RootExecutionStart,
) (_ runs.ExecutorRef, err error) {
	finishAssembly, err := i.sessions.beginAssembly()
	if err != nil {
		return runs.ExecutorRef{}, err
	}
	defer finishAssembly()
	start = start.Clone()
	if err := start.SessionID.Validate(); err != nil {
		return runs.ExecutorRef{}, fmt.Errorf("execution: interaction: %w", err)
	}
	if err := start.RunID.Validate(); err != nil {
		return runs.ExecutorRef{}, fmt.Errorf("execution: interaction: %w", err)
	}
	if !start.Root().StartID().Valid() {
		return runs.ExecutorRef{}, fmt.Errorf("%w: invalid Scope start identity", runs.ErrInvalidStart)
	}
	if err := start.Validate(); err != nil {
		return runs.ExecutorRef{}, err
	}
	if start.Options != nil && start.Options.MaxOutputTokens != nil {
		selected, err := i.config.ChatResolver.ResolveChat(ctx, flamemodel.Interaction, start.ModelSelection)
		if err != nil {
			return runs.ExecutorRef{}, fmt.Errorf("execution: resolve interaction chat: %w", err)
		}
		if _, err := selected.TokenLimits().InputCeiling(start.Options.MaxOutputTokens); err != nil {
			return runs.ExecutorRef{}, fmt.Errorf("%w: %w", runs.ErrInvalidRunOptions, err)
		}
	}
	ref := newExecutorRef(start.SessionID)
	session, err := i.assembleInteraction(ctx, ref, start, nil)
	if err != nil {
		return runs.ExecutorRef{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, i.discardInteraction(session))
		}
	}()
	deployments, err := session.state.boundDeployments()
	if err != nil {
		return runs.ExecutorRef{}, err
	}
	messages := slices.Concat([]chat.Message{start.SystemMessage()}, start.Conversation)
	if err := deployments.toolGroups[tool.GroupRoot].manifest.RebindDisclosures(messages); err != nil {
		return runs.ExecutorRef{}, fmt.Errorf("execution: interaction: %w", err)
	}
	input, err := scoperun.EncodePayload(interaction.Input{
		Messages: messages, Options: executionOptions(start.ModelSelection, start.Options),
	})
	if err != nil {
		return runs.ExecutorRef{}, fmt.Errorf("execution: encode interaction input: %w", err)
	}
	session.input = input
	if err := i.publishInteraction(ctx, session); err != nil {
		return runs.ExecutorRef{}, err
	}
	return ref, nil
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
	if err := session.installDeployments(deployments); err != nil {
		return nil, errors.Join(err, deployments.close())
	}
	return session, nil
}

// restoreInteraction assembles the execution that a checkpoint describes.
func (i *InteractionExecutor) restoreInteraction(ctx context.Context, ref runs.ExecutorRef, continuation runs.ExecutionContinuation, checkpoint *interactionCheckpointState) (*interactionSession, error) {
	// A cold resume must be able to load its provider before consuming the
	// answer. The next request still resolves its own release and connection.
	start := checkpoint.restoredStart(continuation)
	if _, err := i.config.ChatResolver.ResolveChat(ctx, flamemodel.Interaction, start.ModelSelection); err != nil {
		return nil, restorationError(err)
	}
	session, err := i.assembleInteraction(ctx, ref, start, checkpoint)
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

func (i *InteractionExecutor) interactionToolConfiguration(manifest toolset.Manifest, observed map[tool.Identity]*observedInteractionTool) ([]byte, error) {
	visible, err := toolConfigurations(manifest.Visible, observed)
	if err != nil {
		return nil, err
	}
	deferred, err := toolConfigurations(manifest.Deferred, observed)
	if err != nil {
		return nil, err
	}
	// Deferred authority is a set; discovery owns its presentation order.
	// Reconnection order must not change a waiting execution's identity.
	slices.SortFunc(deferred, func(a, b toolConfiguration) int {
		return strings.Compare(a.Identity.Ref.String(), b.Identity.Ref.String())
	})
	releases := lo.Map(manifest.Plugins, func(release plugin.Dependency, _ int) string { return release.String() })
	configuration, err := scoperun.EncodePayload(struct {
		Plugins           []string                   `json:"plugins"`
		ToolResultOffload *toolResultOffloadIdentity `json:"toolResultOffload,omitzero"`
		VisibleTools      []toolConfiguration        `json:"visibleTools,omitempty"`
		DeferredTools     []toolConfiguration        `json:"deferredTools,omitempty"`
	}{releases, i.offload.identity(), visible, deferred})
	if err != nil {
		return nil, fmt.Errorf("encode interaction tool configuration identity: %w", err)
	}
	return configuration.JSON(), nil
}

type toolConfiguration struct {
	Definition toolcontract.Definition `json:"definition"`
	Identity   tool.Identity           `json:"identity"`
}

func toolConfigurations(tools []toolcontract.Tool, observed map[tool.Identity]*observedInteractionTool) ([]toolConfiguration, error) {
	configurations := make([]toolConfiguration, 0, len(tools))
	for _, executable := range tools {
		identity, err := toolset.Identify(executable)
		if err != nil {
			return nil, err
		}
		owner := observed[identity]
		if owner == nil {
			return nil, fmt.Errorf("tool %s has no admitted contract", identity.Ref)
		}
		configurations = append(configurations, toolConfiguration{Definition: owner.Definition(), Identity: identity})
	}
	return configurations, nil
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

func (i *interactionSession) installDeployments(deployments *interactionDeploymentSet) error {
	if deployments == nil || !deployments.root.Valid() {
		return errors.New("execution: install invalid interaction deployments")
	}
	i.state.mu.Lock()
	i.state.deployments = deployments
	i.deployment = deployments.root
	i.state.mu.Unlock()
	return nil
}

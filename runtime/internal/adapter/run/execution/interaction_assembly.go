package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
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
		return runs.ExecutorRef{}, fmt.Errorf("execution: Interaction: %w", err)
	}
	if err := start.RunID.Validate(); err != nil {
		return runs.ExecutorRef{}, fmt.Errorf("execution: Interaction: %w", err)
	}
	if !interactionStartID(start.SessionID, start.RunID).Valid() {
		return runs.ExecutorRef{}, fmt.Errorf("%w: invalid Scope start identity", runs.ErrInvalidStart)
	}
	if err := start.Validate(); err != nil {
		return runs.ExecutorRef{}, err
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
	messages := append([]corechat.Message{start.SystemMessage()}, cloneChatMessages(start.Conversation)...)
	if err := deployments.toolGroups[domaintool.GroupRoot].manifest.RebindDisclosures(messages); err != nil {
		return runs.ExecutorRef{}, fmt.Errorf("execution: Interaction: %w", err)
	}
	input, err := scoperun.EncodePayload(interaction.Input{
		Messages: messages, Options: executionOptions(start.ModelSelection, start.Options),
	})
	if err != nil {
		return runs.ExecutorRef{}, fmt.Errorf("execution: encode Interaction input: %w", err)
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
	restoration, err := i.restoreInteractionSources(ctx, checkpoint)
	if err != nil {
		return nil, err
	}
	var resolved modeladapter.ResolvedChat
	if checkpoint != nil {
		resolved, err = i.config.ChatResolver.RestoreChat(ctx, flamemodel.Interaction, start.ModelSelection, checkpoint.modelProvider)
	} else {
		resolved, err = i.resolveChat(ctx, start.ModelSelection)
	}
	if err != nil {
		return nil, err
	}
	transferred := false
	defer func() {
		if !transferred {
			err = errors.Join(err, resolved.Close(ctx))
		}
	}()
	model := resolved.Model()
	streamer, _ := resolved.Streamer()
	counter, _ := resolved.InputTokenCounter()
	telemetry, err := otelagent.NewObserver(otelagent.ObserverConfig{})
	if err != nil {
		return nil, fmt.Errorf("execution: observe Interaction execution: %w", err)
	}
	selected, err := modeladapter.NewSelectedChat(start.ModelSelection, resolved)
	if err != nil {
		return nil, err
	}
	if err := validateModelOutputReservation(selected.TokenLimits(), start.Options); err != nil {
		return nil, err
	}
	composition, err := i.reachComposition(ctx, checkpoint)
	if err != nil {
		return nil, err
	}
	session := i.newSession(ref, start, telemetry)
	session.selectedChat, session.composition = selected, composition
	transferred = true
	i.sessions.own(session)
	defer func() {
		if err != nil {
			err = errors.Join(err, i.discardInteraction(session))
		}
	}()
	model, streamer = i.config.CallComposition.Bind(model, streamer, composition.observers)
	observed, err := newObservedInteractionModel(model, streamer, session)
	if err != nil {
		return nil, fmt.Errorf("execution: observe Interaction model: %w", err)
	}
	storeTelemetry, err := otelagent.NewMiddleware(otelagent.MiddlewareConfig{})
	if err != nil {
		return nil, fmt.Errorf("execution: observe Interaction store: %w", err)
	}
	session.deltas = make(chan scoperun.Delta, i.policy.deltaBufferCapacity)
	session.engine, err = scoperun.New(session.lifetime.execution, scoperun.Config{
		Store: storeTelemetry.Store(session), Build: scoperun.Build(i.buildID.String()),
		ProcessAdmitter: scoperun.ProcessAdmitterFunc(session.admitProcess),
		Deltas:          session.deltas, TreeLimits: interactionTreeLimits(start),
	})
	if err != nil {
		return nil, fmt.Errorf("execution: build Interaction Runtime: %w", err)
	}
	deployments, err := i.buildInteractionDeployments(
		runExecutionContext(ctx, rootExecutionScope(start), start), session, start, observed, counter, restoration,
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
	session, err := i.assembleInteraction(ctx, ref, checkpoint.restoredStart(continuation), checkpoint)
	return session, restorationError(err)
}

// restorationError tells an execution that can never go on, because a plugin
// changed, from one whose plugin cannot run right now.
func restorationError(err error) error {
	switch {
	case errors.Is(err, plugin.ErrStale):
		return fmt.Errorf("%w: %w", runs.ErrExecutorStateLost, err)
	case errors.Is(err, plugin.ErrUnavailable):
		return fmt.Errorf("%w: %w", runs.ErrOriginalSourcePending, err)
	default:
		return err
	}
}

func (i *InteractionExecutor) interactionConfiguration(
	session *interactionSession,
	group domaintool.Group,
	toolAuthority string,
	depth uint32,
) ([]byte, error) {
	configuration, err := scoperun.EncodePayload(struct {
		Provider        string                     `json:"provider"`
		Model           string                     `json:"model"`
		Streaming       bool                       `json:"streaming"`
		Group           domaintool.Group           `json:"group"`
		ToolAuthority   string                     `json:"toolAuthority,omitempty"`
		Depth           uint32                     `json:"depth"`
		DelegateOptions corechat.Options           `json:"delegateOptions"`
		Instructions    string                     `json:"instructions"`
		Composition     interactionCompositionWire `json:"composition"`
	}{
		Provider: session.start.ModelSelection.Provider(), Model: session.start.ModelSelection.Model(),
		Streaming: i.config.StreamModelResponses,
		Group:     group, ToolAuthority: toolAuthority, Depth: depth,
		Instructions: session.start.Instructions, DelegateOptions: delegatedExecutionOptions(session.start),
		Composition: session.composition.wire(),
	})
	if err != nil {
		return nil, fmt.Errorf("execution: encode Interaction configuration identity: %w", err)
	}
	return configuration.JSON(), nil
}

func (i *InteractionExecutor) interactionToolConfiguration(manifest toolset.Manifest, observed map[domaintool.Ref]*observedInteractionTool) ([]byte, error) {
	visible, err := toolIdentities(manifest.Visible, observed)
	if err != nil {
		return nil, err
	}
	deferred, err := toolIdentities(manifest.Deferred, observed)
	if err != nil {
		return nil, err
	}
	// Deferred authority is a set; discovery owns its presentation order.
	// Reconnection order must not change a waiting execution's identity.
	slices.SortFunc(deferred, func(a, b toolConfigurationIdentity) int {
		return strings.Compare(a.Reference, b.Reference)
	})
	releases := lo.Map(manifest.Plugins, func(release plugin.Dependency, _ int) string { return release.String() })
	configuration, err := scoperun.EncodePayload(struct {
		Plugins           []string                    `json:"plugins"`
		ToolResultOffload *toolResultOffloadIdentity  `json:"toolResultOffload,omitzero"`
		VisibleTools      []toolConfigurationIdentity `json:"visibleTools,omitempty"`
		DeferredTools     []toolConfigurationIdentity `json:"deferredTools,omitempty"`
	}{releases, i.policy.toolResultOffload.identity(), visible, deferred})
	if err != nil {
		return nil, fmt.Errorf("execution: encode Interaction Tool configuration identity: %w", err)
	}
	return configuration.JSON(), nil
}

type toolConfigurationIdentity struct {
	Definition        toolcontract.Definition `json:"definition"`
	Reference         string                  `json:"reference"`
	SourceFingerprint string                  `json:"sourceFingerprint,omitempty"`
}

func toolIdentities(tools []toolcontract.Tool, observed map[domaintool.Ref]*observedInteractionTool) ([]toolConfigurationIdentity, error) {
	identities := make([]toolConfigurationIdentity, 0, len(tools))
	for _, executable := range tools {
		ref, err := toolset.Identify(executable)
		if err != nil {
			return nil, err
		}
		owner := observed[ref]
		if owner == nil {
			return nil, fmt.Errorf("execution: Tool %s has no admitted contract", ref)
		}
		identities = append(identities, toolConfigurationIdentity{Definition: owner.Definition(), Reference: ref.String(), SourceFingerprint: owner.sourceFingerprint.String()})
	}
	return identities, nil
}

func (i *InteractionExecutor) discardInteraction(session *interactionSession) error {
	cleanupCtx, cancel := context.WithTimeout(
		context.WithoutCancel(session.lifetime.execution),
		executionCleanupTimeout,
	)
	defer cancel()
	if err := session.release(cleanupCtx); err != nil {
		return fmt.Errorf("execution: discard Interaction %q: %w", session.ref.ExecutorID, err)
	}
	i.sessions.remove(session)
	return nil
}

package execution

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

type interactionDeploymentSet struct {
	// Connection publication can occur between group resolutions. Recovery must
	// retain each group's authority rather than reconstructing their union.
	toolGroups map[tool.Group]interactionToolGroup
	root       scoperun.Program[scoperun.Payload, scoperun.Payload]
	layers     map[scoperun.ProgramRef]interactionLayer
}

// Delegated layers share the same tools but only a layer with a successor
// offers delegate_task. A rejected proposal still belongs to its own layer.
type interactionLayer struct {
	program  scoperun.Program[interaction.Input, interaction.Output]
	delegate scoperun.Program[scoperun.Payload, scoperun.Payload]
	observed map[string]*observedInteractionTool
}

// Names select a Tool within a layer. A retained call also has to match
// the source and authority originally bound to that name.
func (l interactionLayer) capturedTool(start runs.ToolCallStarted) *observedInteractionTool {
	owner := l.observed[start.ToolName]
	if owner == nil || owner.offer.Identity != start.Tool {
		return nil
	}
	return owner
}

func (l interactionLayer) delegateTarget(name string) (scoperun.Program[scoperun.Payload, scoperun.Payload], bool) {
	return l.delegate, name == delegateToolName && l.delegate.Valid()
}

func (i *interactionDeploymentSet) interactionRefs() []scoperun.ProgramRef {
	return slices.Collect(maps.Keys(i.layers))
}

func (i *interactionDeploymentSet) close() error {
	if i == nil {
		return nil
	}
	var err error
	for _, group := range i.toolGroups {
		err = errors.Join(err, group.manifest.Close())
	}
	return err
}

func (i *interactionDeploymentSet) interactionChild(reference scoperun.ProgramRef) bool {
	_, interaction := i.layers[reference]
	return interaction && reference != i.root.Ref()
}

type interactionDeploymentBuilder struct {
	executor     *InteractionExecutor
	session      *interactionSession
	instructions chat.Message
	deployments  *interactionDeploymentSet
}

func (i *InteractionExecutor) buildInteractionDeployments(
	ctx context.Context,
	session *interactionSession,
	checkpoint *interactionCheckpointState,
) (_ *interactionDeploymentSet, err error) {
	start := session.start
	deployments := &interactionDeploymentSet{
		toolGroups: make(map[tool.Group]interactionToolGroup),
		layers:     make(map[scoperun.ProgramRef]interactionLayer),
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, deployments.close())
		}
	}()
	var maxDepth int
	groups := []tool.Group{tool.GroupRoot}
	if start.ChildRunAdmissionEnabled {
		maxDepth = defaultDelegateDepth
		if start.RestrictedTools != nil {
			maxDepth = 1
		}
		groups = append(groups, tool.GroupDelegated)
	}
	for _, group := range groups {
		manifest, err := i.resolveInteractionManifest(ctx, group, checkpoint, start.RestrictedTools)
		if err != nil {
			return nil, err
		}
		bound, err := i.bindInteractionToolGroup(manifest, session)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("execution: bind interaction tool group %s: %w", group, err), manifest.Close())
		}
		deployments.toolGroups[group] = bound
	}

	builder := interactionDeploymentBuilder{
		executor: i, session: session, instructions: start.SystemMessage(), deployments: deployments,
	}
	var next scoperun.Program[scoperun.Payload, scoperun.Payload]
	for depth := maxDepth; depth >= 0; depth-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		next, err = builder.buildAtDepth(depth, next)
		if err != nil {
			return nil, err
		}
	}
	deployments.root = next
	return deployments, nil
}

func (i *interactionDeploymentBuilder) buildAtDepth(depth int, next scoperun.Program[scoperun.Payload, scoperun.Payload]) (scoperun.Program[scoperun.Payload, scoperun.Payload], error) {
	group, definitionName, definitionDescription := layerIdentity(depth)
	bound := i.deployments.toolGroups[group]
	layer := interactionLayer{delegate: next, observed: bound.observed}
	tools, err := layer.toolSet(bound.entries)
	if err != nil {
		return scoperun.Program[scoperun.Payload, scoperun.Payload]{}, fmt.Errorf("execution: offer tools at depth %d: %w", depth, err)
	}
	configuration, err := i.executor.interactionConfiguration(i.session, group, bound.authority, uint32(depth))
	if err != nil {
		return scoperun.Program[scoperun.Payload, scoperun.Payload]{}, err
	}
	model := newInteractionModel(
		i.executor.config.Compactor, i.executor.config.WorkingContexts,
		i.session, i.instructions, bound.manifest,
	)
	config := interaction.Config{
		Name: definitionName, Description: definitionDescription,
		Revision:            i.executor.buildID.String() + ":" + scoperun.ComputeDigest(configuration).String(),
		Model:               interaction.StreamModel(interaction.StreamModelConfig{Streamer: model}),
		ContextPreparer:     model,
		Tools:               tools,
		CompletionValidator: validateConversationOutput,
	}
	build := i.session.engine.Build()
	program, err := interaction.Compile(build, config)
	if err != nil {
		return scoperun.Program[scoperun.Payload, scoperun.Payload]{}, fmt.Errorf("execution: compile interaction at depth %d: %w", depth, err)
	}
	layer.program = program
	i.deployments.layers[program.Ref()] = layer
	deployment := program.Erase()
	if depth > 0 {
		adapted, err := compileDelegatedInteraction(build,
			fmt.Sprintf("flame.runtime.delegated_task.depth%d", depth),
			config.Revision, program, i.instructions, delegatedExecutionOptions(i.session.start))
		if err != nil {
			return scoperun.Program[scoperun.Payload, scoperun.Payload]{}, err
		}
		deployment = adapted.Erase()
	}
	return deployment, nil
}

// A User message because providers hoist System messages into the instruction
// block ahead of the cached conversation prefix.
func deferredCatalogMessage(manifest toolset.Manifest) []chat.Message {
	catalog := manifest.DeferredCatalog()
	if catalog == "" {
		return nil
	}
	return []chat.Message{conversation.DeferredTools.Message(catalog)}
}

func layerIdentity(depth int) (group tool.Group, name, description string) {
	if depth == 0 {
		return tool.GroupRoot, interactionDefinitionName, interactionDefinitionDescription
	}
	return tool.GroupDelegated, delegatedDefinitionName(depth), delegatedDefinitionDescription
}

func delegatedDefinitionName(depth int) string {
	return fmt.Sprintf("%s.delegate.depth%d", interactionDefinitionName, depth)
}

func (l interactionLayer) toolSet(entries []interaction.ToolEntry) (interaction.ToolSet, error) {
	if l.delegate.Valid() {
		delegate, err := interaction.NewDelegate(interaction.DelegateConfig{
			Name: delegateToolName, Description: delegateDescription,
			Child: scoperun.ChildBinding{Program: l.delegate},
		})
		if err != nil {
			return interaction.ToolSet{}, err
		}
		entries = append(slices.Clip(entries), interaction.ToolEntry{Delegate: delegate, Loading: chat.ToolLoadingEager})
	}
	if len(entries) == 0 {
		return interaction.ToolSet{}, nil
	}
	return interaction.NewToolSet(interaction.ToolSetConfig{Entries: entries})
}

func interactionTreeLimits(start runs.RootExecutionStart) scoperun.TreeLimits {
	limits := scoperun.DefaultTreeLimits()
	limits.MaxDepth = 2 * defaultDelegateDepth
	limits.MaxActiveChildren = 4
	if !start.ChildRunAdmissionEnabled {
		limits.MaxDepth = 1
		limits.MaxActiveChildren = 1
	}
	return limits
}

func (i *InteractionExecutor) resolveInteractionManifest(
	ctx context.Context,
	group tool.Group,
	checkpoint *interactionCheckpointState,
	restrictions *tool.Restrictions,
) (toolset.Manifest, error) {
	var retained *toolset.Retained
	if checkpoint != nil {
		captured, found := checkpoint.toolGroups[group]
		if !found {
			return toolset.Manifest{}, errors.New("execution: captured tool group is missing")
		}
		retained = &toolset.Retained{Capture: captured, Plugins: checkpoint.plugins}
	}
	manifest, err := i.config.ToolResolver.Manifest(ctx, group, retained, restrictions)
	if err != nil {
		return toolset.Manifest{}, fmt.Errorf("execution: resolve interaction %s tools: %w", group, err)
	}
	return manifest, nil
}

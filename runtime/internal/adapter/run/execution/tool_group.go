package execution

import (
	"context"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type interactionToolGroup struct {
	manifest  toolset.Manifest
	tools     interaction.ToolSet
	authority string
	contracts map[domaintool.Ref]toolcontract.Contract
	observed  map[domaintool.Ref]*observedInteractionTool
}

func (i *InteractionExecutor) bindInteractionToolGroup(ctx context.Context, manifest toolset.Manifest, session *interactionSession, start runs.RootExecutionStart) (interactionToolGroup, error) {
	visible, deferred, contracts, observed, err := wrapInteractionTools(ctx, manifest, session, i.config, i.policy.toolResultOffload, start)
	if err != nil {
		return interactionToolGroup{}, err
	}
	group := interactionToolGroup{manifest: manifest, contracts: contracts, observed: observed}
	if len(visible)+len(deferred) == 0 {
		return group, nil
	}
	configuration, err := i.interactionToolConfiguration(manifest, observed)
	if err != nil {
		return interactionToolGroup{}, err
	}
	group.authority = scoperun.ComputeDigest(configuration).String()
	// Scope requires a ToolSet Revision exactly when a Tool declares a concurrency policy.
	var revision string
	if slices.ContainsFunc(slices.Collect(maps.Values(observed)), func(tool *observedInteractionTool) bool { return tool.concurrent != nil }) {
		revision = i.buildID.String() + ":" + group.authority
	}
	entries := make([]interaction.ToolEntry, 0, len(visible)+len(deferred))
	for _, executable := range visible {
		entries = append(entries, interaction.ToolEntry{Tool: executable, Loading: chat.ToolLoadingEager})
	}
	for _, executable := range deferred {
		entries = append(entries, interaction.ToolEntry{Tool: executable, Loading: chat.ToolLoadingDeferred})
	}
	group.tools, err = interaction.NewToolSet(interaction.ToolSetConfig{
		Revision:           revision,
		Entries:            entries,
		MaxConcurrentCalls: i.policy.maxConcurrentToolCalls,
	})
	if err != nil {
		return interactionToolGroup{}, err
	}
	return group, nil
}

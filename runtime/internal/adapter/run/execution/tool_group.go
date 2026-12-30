package execution

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

type interactionToolGroup struct {
	manifest  toolset.Manifest
	entries   []interaction.ToolEntry
	authority string
	observed  map[tool.Identity]*observedInteractionTool
}

func (i *InteractionExecutor) bindInteractionToolGroup(manifest toolset.Manifest, session *interactionSession) (interactionToolGroup, error) {
	group := interactionToolGroup{manifest: manifest}
	count := len(manifest.Visible) + len(manifest.Deferred)
	if count == 0 {
		return group, nil
	}
	group.entries = make([]interaction.ToolEntry, 0, count)
	group.observed = make(map[tool.Identity]*observedInteractionTool, count)
	bind := func(tools []*toolset.Offer, loading chat.ToolLoading) ([]toolConfiguration, error) {
		configuration := make([]toolConfiguration, len(tools))
		for index, offered := range tools {
			binding, err := toolcontract.Bind(offered)
			if err != nil {
				return nil, fmt.Errorf("bind %s: %w", offered.Identity.Ref, err)
			}
			observed := &observedInteractionTool{
				offer: offered, contract: binding.Contract(), session: session,
				authorizer: i.config.ToolAuthorizer, hooks: i.config.WorkingContexts, offloadPolicy: i.offload,
			}
			if offered.Identity.Ref.IsBuiltIn(builtin.RunScript) {
				observed.scriptCatalog = group.observed
			}
			group.observed[offered.Identity] = observed
			group.entries = append(group.entries, interaction.ToolEntry{Tool: observed, Loading: loading})
			configuration[index] = toolConfiguration{Definition: observed.Definition(), Identity: offered.Identity}
		}
		return configuration, nil
	}
	visible, err := bind(manifest.Visible, chat.ToolLoadingEager)
	if err != nil {
		return interactionToolGroup{}, err
	}
	deferred, err := bind(manifest.Deferred, chat.ToolLoadingDeferred)
	if err != nil {
		return interactionToolGroup{}, err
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
		return interactionToolGroup{}, fmt.Errorf("encode tool authority: %w", err)
	}
	group.authority = scoperun.ComputeDigest(configuration.JSON()).String()
	return group, nil
}

type toolConfiguration struct {
	Definition toolcontract.Definition `json:"definition"`
	Identity   tool.Identity           `json:"identity"`
}

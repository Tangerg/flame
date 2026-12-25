package pluginservices

import (
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
)

// Only reads that resolve a live source depend on its selection. The MCP
// coordinator publishes its own directory changes after reconciliation.
func SelectionResources(role string) []invalidation.Resource {
	switch role {
	case mcpconnector.Reference:
		return []invalidation.Resource{invalidation.Approvals}
	case goalworkflow.Reference, planworkflow.Reference, codemode.Reference:
		return []invalidation.Resource{invalidation.Tools}
	case skillprovider.Reference:
		return []invalidation.Resource{invalidation.Skills, invalidation.Tools}
	case hookprovider.Reference:
		return []invalidation.Resource{invalidation.Hooks}
	}
	if _, scoped := extension.ProviderFromRole(role); scoped {
		return []invalidation.Resource{invalidation.Models}
	}
	return nil
}

// dataNotices names the client reads that a change of a contribution's data can
// reach. Reviews are read from their provider together with the library's files.
func dataNotices(source plugin.ContributionSource) []invalidation.Notice {
	notices := []invalidation.Notice{{Resource: invalidation.PluginData, Source: source.Member()}}
	if source.Contract == skillprovider.Reference {
		notices = append(notices, invalidation.Notice{Resource: invalidation.Skills})
	}
	return notices
}

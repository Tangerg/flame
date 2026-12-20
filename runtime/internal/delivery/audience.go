package delivery

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (m MethodMeta) checkAudience(ctx context.Context) error {
	if operation.GrantFrom(ctx) != nil {
		switch m.Name {
		case RuntimeDescribe, WorkspacesResolve, workspacesList, workspaceFilesList, workspaceFilesSearch, workspaceFilesRead:
			return nil
		default:
			return protocol.ErrAudienceForbidden
		}
	}
	_, backend := operation.ActorFrom(ctx)
	_, component := operation.ComponentFrom(ctx)
	if m.Name == HostInvalidate && !backend {
		return protocol.ErrAudienceForbidden
	}
	if backend || component {
		switch m.Name {
		case HostOpenRealm, HostAcquire, HostSeal, PluginsInstall, PluginsStage, PluginsSelect, PluginsSetReleaseTracking, PluginsConfigure, PluginsSetEnablement, PluginsUninstall, PluginsRetention, BindingsChoose, BindingsCompose:
			return protocol.ErrForbidden
		}
	}
	if backend {
		if m.Operation == OperationExtension {
			return protocol.ErrAudienceForbidden
		}
		switch m.Name {
		case guidanceList, SkillsDiscoveredGet, SkillsReview:
			return protocol.ErrPathForbidden
		case providersTest, mcpServersTest:
			return protocol.ErrTestForbidden
		case hooksSetTrust:
			return protocol.ErrLaunchForbidden
		case feedbackCreate, hooksList, SkillsSetState, SkillsLibraryList, SkillsProposalsList, SkillsDiscoveredList:
			return protocol.ErrAudienceForbidden
		case hostExecutables:
			return protocol.ErrForbidden
		}
	}
	return nil
}

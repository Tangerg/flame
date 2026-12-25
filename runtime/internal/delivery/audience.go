package delivery

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func allowsProfessionalCalls(ctx context.Context) bool {
	_, backend := operation.ActorFrom(ctx)
	return !backend && operation.GrantFrom(ctx) == nil
}

func (m MethodMeta) checkAudience(ctx context.Context) error {
	if m.Operation == OperationExtension && !allowsProfessionalCalls(ctx) {
		return protocol.ErrAudienceForbidden
	}
	if operation.GrantFrom(ctx) != nil {
		switch m.Name {
		case RuntimeDescribe, WorkspacesResolve, workspacesList, workspaceFilesList, workspaceFilesPaths, workspaceFilesSearch, workspaceFilesRead:
			return nil
		default:
			return protocol.ErrAudienceForbidden
		}
	}
	_, backend := operation.ActorFrom(ctx)
	b, component := operation.ComponentFrom(ctx)
	if m.Name == HostInvalidate && !backend {
		return protocol.ErrAudienceForbidden
	}
	if backend || component {
		switch m.Name {
		case HostOpenRealm, HostAcquire, HostSeal, PluginsInstall, PluginsStage, PluginsSelect, PluginsSetManagement, PluginsSetReleaseTracking, PluginsConfigure, PluginsSetEnablement, PluginsUninstall, PluginsRetention, BindingsChoose, BindingsCompose:
			return protocol.ErrForbidden
		}
	}
	if component && !componentMethod(b, m.Name) {
		return protocol.ErrAudienceForbidden
	}
	if backend {
		switch m.Name {
		case guidanceList, SkillsDiscoveredGet, SkillsReview:
			return protocol.ErrPathForbidden
		case providersTest, mcpServersTest:
			return protocol.ErrTestForbidden
		case hooksSetTrust:
			return protocol.ErrLaunchForbidden
		case SessionsAcknowledgeEffects, feedbackCreate, hooksList, SkillsSetState, SkillsLibraryList, SkillsProposalsList, SkillsDiscoveredList:
			return protocol.ErrAudienceForbidden
		case hostExecutables:
			return protocol.ErrForbidden
		}
	}
	return nil
}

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
	if !m.serves(ctx) {
		return protocol.ErrAudienceForbidden
	}
	return nil
}

func (m MethodMeta) serves(ctx context.Context) bool {
	if m.Operation == OperationExtension && !allowsProfessionalCalls(ctx) {
		return false
	}
	if operation.GrantFrom(ctx) != nil {
		switch m.Name {
		case RuntimeDescribe, WorkspacesResolve, workspacesList, workspaceFilesList, workspaceFilesPaths, workspaceFilesSearch, workspaceFilesRead:
			return true
		}
		return false
	}
	_, backend := operation.ActorFrom(ctx)
	binding, component := operation.ComponentFrom(ctx)
	served := true
	switch m.Name {
	case HostInvalidate:
		served = backend
	case HostOpenRealm, HostAcquire, HostSeal, PluginsInstall, PluginsStage, PluginsSelect, PluginsSetManagement, PluginsSetReleaseTracking, PluginsConfigure, PluginsSetEnablement, PluginsUninstall, PluginsRetention, BackendsRestart, BindingsChoose, BindingsCompose:
		served = !backend && !component
	case SessionsAcknowledgeEffects, feedbackCreate, guidanceList, hooksList, hooksSetTrust, hostExecutables, mcpServersTest, providersTest,
		SkillsDiscoveredGet, SkillsDiscoveredList, SkillsLibraryList, SkillsProposalsList, SkillsReview, SkillsSetState:
		served = !backend
	}
	return served && (!component || componentMethod(binding, m.Name))
}

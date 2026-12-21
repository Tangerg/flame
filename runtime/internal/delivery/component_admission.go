package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framehost "github.com/Tangerg/frame/runtime/host"
)

// Transport metadata is the only source of a browser credential. An
// unrecognized or expired use must never drop through to owner authority.
func (e *Endpoint) authorizeBrowser(ctx context.Context, name Name, params any) (context.Context, error) {
	credentials := pluginbrowser.FromContext(ctx)
	if credentials == (pluginbrowser.Credentials{}) && name != HostAcquire && name != HostSeal && name != HostOpenRealm {
		return ctx, nil
	}
	if _, managed := operation.ActorFrom(ctx); managed {
		return nil, protocol.ErrForbidden
	}
	switch in := params.(type) {
	case protocol.OpenRealmRequest:
		if credentials != (pluginbrowser.Credentials{}) {
			return nil, protocol.ErrRealmInvalid
		}
		return ctx, nil
	case protocol.AcquireComponentRequest:
		return ctx, browserError(e.target.pluginBrowser.Authenticate(ctx, framehost.RealmID(in.RealmID)))
	case protocol.SealRealmRequest:
		return ctx, browserError(e.target.pluginBrowser.Authenticate(ctx, framehost.RealmID(in.RealmID)))
	}
	if _, preparing := credentials.Preparation(); preparing && name == PluginsAsset {
		return ctx, nil
	}
	if credentials.Realm == "" || credentials.Use == "" {
		return nil, protocol.ErrForbidden
	}
	ctx, err := e.BindBrowser(ctx)
	if err != nil {
		if errors.Is(err, plugin.ErrStale) || errors.Is(err, pluginbrowser.ErrRealm) {
			switch name {
			case PluginsAsset, PluginsCall, PluginsStream:
				return nil, protocol.ErrBindingStale
			}
			return nil, protocol.ErrForbidden
		}
		return nil, err
	}
	binding, ok := operation.ComponentFrom(ctx)
	if !ok {
		return nil, protocol.ErrForbidden
	}
	if name == stageMethod && !componentMethod(binding, name) {
		return nil, protocol.ErrAudienceForbidden
	}
	switch in := params.(type) {
	case protocol.ReadPluginLocaleRequest:
		if in.InstallationID != binding.Installation.String() || in.Release != binding.Digest.String() {
			return nil, protocol.ErrForbidden
		}
	case protocol.CallPluginRequest:
		if !componentAllowsSource(ctx, in.Source) {
			return nil, protocol.ErrAudienceForbidden
		}
	}
	return ctx, nil
}

func componentAllowsSource(ctx context.Context, source protocol.Source) bool {
	binding, ok := operation.ComponentFrom(ctx)
	if ok && binding.Effective.Scope == extension.ComponentScopeFile {
		return false
	}
	return !ok || binding.Contribution == "" || source.InstallationID == binding.Installation.String() && source.Release == binding.Digest.String() && source.ContributionID == binding.Contribution.String()
}

// BindBrowser resolves a Use once, before checking the caller's scope. Realm
// control and module preparation run as their authenticated host, before use.
func (e *Endpoint) BindBrowser(ctx context.Context) (context.Context, error) {
	if _, bound := operation.ComponentFrom(ctx); bound {
		return ctx, nil
	}
	credentials := pluginbrowser.FromContext(ctx)
	if _, preparing := credentials.Preparation(); credentials.Use == "" || preparing {
		return ctx, nil
	}
	if _, managed := operation.ActorFrom(ctx); managed || credentials.Realm == "" {
		return nil, protocol.ErrForbidden
	}
	binding, err := e.target.componentUse(ctx, credentials.Use)
	if err != nil {
		return nil, err
	}
	return operation.WithComponent(ctx, binding), nil
}

func (s *Handler) componentUse(ctx context.Context, id string) (pluginbrowser.Binding, error) {
	b, err := s.pluginBrowser.Use(ctx, id)
	if err != nil {
		return pluginbrowser.Binding{}, err
	}
	if err := s.verifyComponentContext(ctx, b.Installation.String(), b.Context); err != nil {
		return pluginbrowser.Binding{}, err
	}
	if b.Context != b.Effective && b.Effective.Scope != extension.ComponentScopeInstallation {
		if err := s.verifyComponentContext(ctx, b.Installation.String(), b.Effective); err != nil {
			return pluginbrowser.Binding{}, err
		}
	}
	return b, nil
}

func (s *Handler) checkComponentAccess(ctx context.Context) error {
	b, ok := operation.ComponentFrom(ctx)
	if !ok {
		return nil
	}
	if _, err := s.componentUse(ctx, b.Grant.ID); err != nil {
		if errors.Is(err, plugin.ErrStale) || errors.Is(err, pluginbrowser.ErrRealm) || errors.Is(err, protocol.ErrComponentInvalid) || errors.Is(err, pluginbrowser.ErrComponent) {
			return protocol.NewFailure(protocol.ErrForbidden, "the component is no longer authorized", err)
		}
		return err
	}
	return nil
}

func componentSession(ctx context.Context, sessionID string) bool {
	b, ok := operation.ComponentFrom(ctx)
	return !ok || b.Effective.Scope != extension.ComponentScopeFile && b.Effective.Scope != extension.ComponentScopeWorkspace && (b.Effective.SessionID == "" || b.Effective.SessionID == sessionID)
}

// Byte reads have no RPC method. For a file Use only staged bytes published
// by that Use are addressable. Module preparation has its own Frame proof.
func componentMethod(binding pluginbrowser.Binding, name Name) bool {
	scope := binding.Effective.Scope
	if binding.TaskCatalog {
		switch name {
		case "", RuntimeDescribe, RuntimeWatch, CommandsGet, CommandsRetire, PluginsAsset, PluginsReadLocale,
			TaskWorktreesList, TaskWorktreesCreate, TaskWorktreesPreview, TaskWorktreesApply, TaskWorktreesRelease,
			WorkspacesResolve, workspacesList, WorkspaceCheckoutGet, SessionsList, SessionsCreate:
			return true
		}
		return false
	}
	if scope == extension.ComponentScopeFile {
		return name == RuntimeDescribe || name == workspaceFilesRead || name == ""
	}
	switch scope {
	case extension.ComponentScopeSession:
		switch name {
		case "", RuntimeDescribe, RuntimeWatch, CommandsGet, CommandsRetire, PluginsAsset, PluginsReadLocale, PluginsContract, PluginsCall, PluginsStream, BindingsResolve, BindingsPoint,
			SessionsGet, sessionsSnapshot, SessionsWatch, SessionsUpdate, historyExport, RunsGet, RunsList, ItemsList, ItemsGet, ItemsResult, InvocationsList, InvocationsAttempts, TrajectoryList, feedbackCreate,
			goalsGet, goalsStart, goalsRevise, goalsClear, goalsStop, goalsResume, planGet, sessionShellsList, sessionShellsSubscribe:
			return true
		}
		return false
	case extension.ComponentScopeToolResult:
		switch name {
		case "", RuntimeDescribe, RuntimeWatch, CommandsGet, CommandsRetire, PluginsAsset, PluginsReadLocale, PluginsContract, PluginsCall, PluginsStream, BindingsResolve, BindingsPoint, ItemsGet, ItemsResult:
			return true
		}
		return false
	case extension.ComponentScopeWorkspace:
		switch name {
		case "", RuntimeDescribe, RuntimeWatch, CommandsGet, CommandsRetire, PluginsAsset, PluginsReadLocale, PluginsContract, PluginsCall, PluginsStream, BindingsResolve, BindingsPoint,
			WorkspaceCheckoutGet, WorkspaceChangesList, WorkspaceDiffGet, workspaceFilesSearch, workspaceFilesList, workspaceFilesRead:
			return true
		}
		return false
	case extension.ComponentScopeClient, extension.ComponentScopeInstallation:
		return true
	}
	return false
}

func allowsComponentTopic(ctx context.Context, topic protocol.Topic) bool {
	b, ok := operation.ComponentFrom(ctx)
	if !ok {
		return true
	}
	if b.TaskCatalog {
		return topic.Name == protocol.TopicTasks && topic.ProjectID == "" && topic.SessionID == "" && topic.WorkspaceID == "" && topic.Source == nil
	}
	target := b.Effective
	if target.WorkspaceID != "" {
		return topic.Name == protocol.TopicWorkspace && topic.WorkspaceID == target.WorkspaceID && topic.ProjectID == "" && topic.SessionID == ""
	}
	if target.SessionID != "" {
		if topic.WorkspaceID != "" || topic.ProjectID != "" || topic.SessionID != "" && topic.SessionID != target.SessionID {
			return false
		}
		if topic.Source != nil {
			return componentAllowsSource(ctx, *topic.Source)
		}
		return target.ItemID == "" && topic.SessionID == target.SessionID
	}
	return true
}

func (s *Handler) checkComponentTarget(ctx context.Context, name Name, members protocol.WireMembers, params any) error {
	b, ok := operation.ComponentFrom(ctx)
	if !ok {
		return nil
	}
	if b.TaskCatalog {
		return s.checkTaskCatalogTarget(ctx, params)
	}
	target := b.Effective
	if name == RunsList && target.SessionID != "" && !members.StringEquals("/sessionId", target.SessionID) {
		return protocol.ErrAudienceForbidden
	}
	if target.SessionID != "" && (members.Has("/sessionId") && !members.StringEquals("/sessionId", target.SessionID) || members.Has("/historyId") && !members.StringEquals("/historyId", target.HistoryID) || target.ItemID != "" && members.Has("/itemId") && !members.StringEquals("/itemId", target.ItemID)) {
		return protocol.ErrAudienceForbidden
	}
	switch name {
	case WorkspaceDiffGet:
		if target.WorkspaceID != "" && !members.StringEquals("/comparison/workspaceId", target.WorkspaceID) {
			return protocol.ErrPathForbidden
		}
	case WorkspaceCheckoutGet, WorkspaceChangesList, workspaceFilesSearch, workspaceFilesList, workspaceFilesRead:
		if target.Scope == extension.ComponentScopeFile && (!members.StringEquals("/path", target.Path) || !members.StringEquals("/version", target.Version)) {
			return protocol.ErrPathForbidden
		}
		if target.WorkspaceID != "" && !members.StringEquals("/workspaceId", target.WorkspaceID) {
			return protocol.ErrPathForbidden
		}
	}
	return nil
}

// Task discovery can span checkouts. Only a live, registered task may be
// used to look up a Session or start a new one from the catalog.
func (s *Handler) checkTaskCatalogTarget(ctx context.Context, params any) error {
	var workspaceID string
	switch in := params.(type) {
	case protocol.ListSessionsRequest:
		workspaceID = in.WorkspaceID
	case protocol.CreateSessionRequest:
		if in.Model != nil || in.Isolated != nil {
			return protocol.ErrAudienceForbidden
		}
		workspaceID = in.WorkspaceID
	case protocol.ListWorkspacesRequest:
		if in.WorkspaceID == "" || in.ProjectID != "" {
			return protocol.ErrAudienceForbidden
		}
		return nil
	case protocol.ResolveWorkspaceRequest:
		if in.Locator.Kind != protocol.LocatorHostPath {
			return protocol.ErrAudienceForbidden
		}
		return nil
	default:
		return nil
	}
	if workspaceID == "" {
		return protocol.ErrAudienceForbidden
	}
	location, err := s.workspaceDiscovery.Require(ctx, workspaceID)
	if err != nil {
		return wireWorkspaceError(err)
	}
	state, err := s.taskWorktrees.Classify(location)
	if err != nil {
		return taskWorktreeError(err)
	}
	if state != workspace.Ready {
		return protocol.ErrAudienceForbidden
	}
	return nil
}

package delivery

import (
	"context"
	"encoding/json/jsontext"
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
		return ctx, wireBrowserError(e.target.PluginBrowser.Authenticate(ctx, framehost.RealmID(in.RealmID)))
	case protocol.SealRealmRequest:
		return ctx, wireBrowserError(e.target.PluginBrowser.Authenticate(ctx, framehost.RealmID(in.RealmID)))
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
	if !ok {
		return true
	}
	if binding.Effective.Scope == extension.ComponentScopeFile {
		return false
	}
	sameRelease := source.InstallationID == binding.Installation.String() && source.Release == binding.Digest.String()
	return binding.Contribution == "" || sameRelease && source.ContributionID == binding.Contribution.String()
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

func (h *handler) componentUse(ctx context.Context, id string) (pluginbrowser.Binding, error) {
	b, err := h.PluginBrowser.Use(ctx, id)
	if err != nil {
		return pluginbrowser.Binding{}, err
	}
	if err := h.verifyComponentContext(ctx, b.Installation.String(), b.Context); err != nil {
		return pluginbrowser.Binding{}, err
	}
	if b.Context != b.Effective && b.Effective.Scope != extension.ComponentScopeInstallation {
		if err := h.verifyComponentContext(ctx, b.Installation.String(), b.Effective); err != nil {
			return pluginbrowser.Binding{}, err
		}
	}
	return b, nil
}

func (h *handler) checkComponentAccess(ctx context.Context) error {
	b, ok := operation.ComponentFrom(ctx)
	if !ok {
		return nil
	}
	if _, err := h.componentUse(ctx, b.Acquired.ID); err != nil {
		if errors.Is(err, plugin.ErrStale) || errors.Is(err, pluginbrowser.ErrRealm) || errors.Is(err, protocol.ErrComponentInvalid) || errors.Is(err, pluginbrowser.ErrComponent) {
			return protocol.NewFailure(protocol.ErrForbidden, "the component is no longer authorized", err)
		}
		return err
	}
	return nil
}

func componentSession(ctx context.Context, sessionID string) bool {
	b, ok := operation.ComponentFrom(ctx)
	if !ok {
		return true
	}
	outside := b.Effective.Scope == extension.ComponentScopeFile || b.Effective.Scope == extension.ComponentScopeWorkspace
	return !outside && (b.Effective.SessionID == "" || b.Effective.SessionID == sessionID)
}

// componentHistory admits a component that was opened on a history or on one Item
// of it. Without an Item it asks for the history as a whole.
func componentHistory(ctx context.Context, key protocol.SessionKey, itemID string) bool {
	b, ok := operation.ComponentFrom(ctx)
	if !ok || b.Effective.SessionID == "" {
		return componentSession(ctx, key.SessionID)
	}
	return componentSession(ctx, key.SessionID) && b.Effective.HistoryID == key.HistoryID &&
		(b.Effective.ItemID == "" || b.Effective.ItemID == itemID)
}

// Discovery and execution both ask this predicate. The capture limits the
// target of an admitted method, independently of the resource that grants it.
func componentMethod(binding pluginbrowser.Binding, name Name) bool {
	scope := binding.Effective.Scope
	switch scope {
	case extension.ComponentScopeClient, extension.ComponentScopeInstallation:
		return true
	case extension.ComponentScopeFile:
		return name == RuntimeDescribe || name == workspaceFilesRead || name == ""
	case extension.ComponentScopeSession, extension.ComponentScopeToolResult, extension.ComponentScopeWorkspace:
	default:
		return false
	}
	switch name {
	case "", RuntimeDescribe, RuntimeWatch, PluginsAsset, PluginsReadLocale:
		return true
	case CommandsGet, CommandsRetire:
		return scope == extension.ComponentScopeSession || binding.Contribution != "" ||
			binding.Has(extension.ResourceTasks) || binding.Has(extension.ResourceTaskSessions)
	case PluginsContract, PluginsCall, PluginsStream, BindingsResolve, BindingsPoint:
		return scope == extension.ComponentScopeSession || binding.Contribution != ""
	case ItemsGet, ItemsResult:
		return scope == extension.ComponentScopeSession || scope == extension.ComponentScopeToolResult
	case SessionsGet, sessionsSnapshot, SessionsContext, SessionsWatch, SessionsUpdate, SessionsCompact, historyExport, RunsGet, RunsList, ItemsList,
		ModelCallsGet, TrajectoryList, feedbackCreate, goalsGet, goalsStart, goalsRevise,
		goalsClear, goalsStop, goalsResume, sessionShellsList, sessionShellsSubscribe:
		return scope == extension.ComponentScopeSession
	case WorkspaceChangesList, WorkspaceDiffGet:
		return binding.Has(extension.ResourceChanges)
	case workspaceFilesSearch, workspaceFilesList, workspaceFilesPaths, workspaceFilesRead:
		return binding.Has(extension.ResourceFiles)
	case WorkspacesResolve, workspacesList, WorkspaceCheckoutGet:
		return binding.Has(extension.ResourceRepositories)
	case TaskWorktreesList, TaskWorktreesCreate, TaskWorktreesPreview, TaskWorktreesApply, TaskWorktreesRelease:
		return binding.Has(extension.ResourceTasks)
	case SessionsList, SessionsCreate:
		return binding.Has(extension.ResourceTaskSessions)
	}
	return false
}

func allowsComponentTopic(ctx context.Context, topic protocol.Topic) bool {
	b, ok := operation.ComponentFrom(ctx)
	if !ok {
		return true
	}
	target := b.Effective
	if target.WorkspaceID != "" {
		if topic.ProjectID != "" || topic.SessionID != "" || topic.Source != nil {
			return false
		}
		switch topic.Name {
		case protocol.TopicTasks:
			return b.Has(extension.ResourceTasks) && topic.WorkspaceID == ""
		case protocol.TopicWorkspace:
			return (b.Has(extension.ResourceChanges) || b.Has(extension.ResourceFiles)) && topic.WorkspaceID == target.WorkspaceID
		}
		return false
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

func (h *handler) checkComponentTarget(ctx context.Context, name Name, members protocol.WireMembers, params any) error {
	b, ok := operation.ComponentFrom(ctx)
	if !ok {
		return nil
	}
	target := b.Effective
	if target.Scope == extension.ComponentScopeWorkspace {
		switch in := params.(type) {
		case protocol.ListSessionsRequest:
			return h.requireTaskWorkspace(ctx, in.WorkspaceID)
		case protocol.CreateSessionRequest:
			if in.Model != nil || in.Isolated != nil {
				return protocol.ErrAudienceForbidden
			}
			return h.requireTaskWorkspace(ctx, in.WorkspaceID)
		case protocol.ListWorkspacesRequest:
			if in.WorkspaceID == "" || in.ProjectID != "" {
				return protocol.ErrAudienceForbidden
			}
		case protocol.ResolveWorkspaceRequest:
			if in.Locator.Kind != protocol.LocatorHostPath && in.Locator.Kind != protocol.LocatorRepository {
				return protocol.ErrAudienceForbidden
			}
		}
	}
	if target.SessionID != "" {
		differs := func(field jsontext.Pointer, want string) bool {
			return members.Has(field) && !members.StringEquals(field, want)
		}
		everyRun := name == RunsList && !members.Has("/sessionId")
		otherItem := target.ItemID != "" && differs("/itemId", target.ItemID)
		if everyRun || otherItem || differs("/sessionId", target.SessionID) || differs("/historyId", target.HistoryID) {
			return protocol.ErrAudienceForbidden
		}
	}
	switch name {
	case WorkspaceChangesList, WorkspaceDiffGet, workspaceFilesSearch, workspaceFilesList, workspaceFilesPaths, workspaceFilesRead:
		if target.Scope == extension.ComponentScopeFile && (!members.StringEquals("/path", target.Path) || !members.StringEquals("/version", target.Version)) {
			return protocol.ErrPathForbidden
		}
		if target.WorkspaceID != "" && !members.StringEquals("/workspaceId", target.WorkspaceID) {
			return protocol.ErrPathForbidden
		}
	}
	return nil
}

// Cross-checkout Session access requires a ready task on every request.
func (h *handler) requireTaskWorkspace(ctx context.Context, workspaceID string) error {
	if workspaceID == "" {
		return protocol.ErrAudienceForbidden
	}
	location, err := h.WorkspaceDiscovery.Require(ctx, workspaceID)
	if err != nil {
		return wireWorkspaceError(err)
	}
	state, err := h.TaskWorktrees.Classify(location)
	if err != nil {
		return wireTaskWorktreeError(err)
	}
	if state != workspace.Ready {
		return protocol.ErrAudienceForbidden
	}
	return nil
}

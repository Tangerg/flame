package runtimebinding

import (
	"context"
	"fmt"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ListSessions(ctx context.Context, query conversation.SessionQuery) (conversation.SessionPage, error) {
	query, err := query.Normalize()
	if err != nil {
		return conversation.SessionPage{}, err
	}
	limit := query.PageSize.Rows()
	request := protocol.ListSessionsRequest{
		PageQuery: protocol.PageQuery{Limit: &limit, Cursor: query.Cursor},
		Search:    query.Search,
		IDPrefix:  query.IDPrefix,
	}
	if query.Workspace != "" {
		resolved, err := r.Resolve(ctx, query.Workspace)
		if err != nil {
			return conversation.SessionPage{}, err
		}
		request.WorkspaceID = resolved.ID
	}
	page, err := r.client.ListSessions(ctx, request, r.callOptions())
	if err != nil {
		return conversation.SessionPage{}, classifyError(err)
	}
	return r.projectSessionPage(ctx, page, query, limit)
}

func (r *Connection) projectSessionPage(ctx context.Context, page *protocol.Page[protocol.SessionCard], query conversation.SessionQuery, limit int) (conversation.SessionPage, error) {
	if page == nil {
		return conversation.SessionPage{}, runtimeContractViolation("list sessions returned a nil page")
	}
	if len(page.Data) > limit {
		return conversation.SessionPage{}, runtimeContractViolation("list sessions returned %d rows for limit %d", len(page.Data), limit)
	}
	pages := pagination.FromCursor(query.Cursor)
	if err := pages.Advance(page.NextCursor); err != nil {
		return conversation.SessionPage{}, runtimeContractViolation("list sessions: %v", err)
	}
	result := conversation.SessionPage{Items: make([]conversation.Session, 0, len(page.Data)), NextCursor: page.NextCursor}
	byID := make(map[string]workspace.Workspace)
	if len(page.Data) > 0 {
		catalog, err := r.List(ctx)
		if err != nil {
			return conversation.SessionPage{}, err
		}
		for _, summary := range catalog {
			byID[summary.Workspace.ID] = summary.Workspace
		}
	}
	for _, value := range page.Data {
		_, found := byID[value.WorkspaceID]
		if !found && value.WorkspaceID != "" {
			// The final binding may have moved after the page was read.
			bound, err := r.sessionWorkspace(ctx, value.WorkspaceID)
			if err != nil {
				return conversation.SessionPage{}, err
			}
			byID[value.WorkspaceID] = bound
		}
		projected := projectSessionCard(value, byID[value.WorkspaceID])
		if query.Workspace != "" && projected.Workspace.Path != query.Workspace {
			return conversation.SessionPage{}, runtimeContractViolation(
				"list sessions for workspace %q returned session %q from %q",
				query.Workspace, projected.ID, projected.Workspace.Path,
			)
		}
		result.Items = append(result.Items, projected)
	}
	if err := requireUniqueIdentities("list sessions", result.Items, func(value conversation.Session) string {
		return value.ID
	}); err != nil {
		return conversation.SessionPage{}, err
	}
	return result, nil
}

func projectSessionCard(value protocol.SessionCard, bound workspace.Workspace) conversation.Session {
	session := conversation.Session{
		ID: value.ID, Title: value.Title, Status: value.Activity, HistoryID: value.HistoryID, LastRootID: value.LastRootID,
		Workspace: bound, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt, Favorite: value.Favorite, Version: value.Version,
	}
	if value.LastRootOutcome != nil {
		session.LastRootOutcome = value.LastRootOutcome.Kind
	}
	return session
}

func (r *Connection) projectSession(ctx context.Context, value protocol.SessionInfo) (conversation.Session, error) {
	bound, err := r.sessionWorkspace(ctx, value.WorkspaceID)
	if err != nil {
		return conversation.Session{}, err
	}
	session := projectSessionCard(value.SessionCard, bound)
	session.DefaultsVersion = value.Defaults.Version
	session.DefaultMaxModelCalls = value.Defaults.MaxModelCalls
	session.PreferencesVersion = value.Preferences.Version
	if model := value.Defaults.Model; model != nil {
		session.Provider, session.Model, session.ReasoningEffort = model.Provider, model.Model, model.ReasoningEffort
	}
	return session, nil
}

func (r *Connection) CreateSession(ctx context.Context, workspacePath string) (conversation.Session, error) {
	var request protocol.CreateSessionRequest
	if workspacePath != "" {
		resolved, err := r.Resolve(ctx, workspacePath)
		if err != nil {
			return conversation.Session{}, err
		}
		request.WorkspaceID = resolved.ID
	}
	created, err := r.client.CreateSession(ctx, request, r.commandOptions())
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	if created == nil || created.ID == "" {
		return conversation.Session{}, runtimeContractViolation("create session returned no identity")
	}
	return r.projectSession(ctx, *created)
}

func (r *Connection) SetFavorite(ctx context.Context, sessionID, version string, favorite bool) (conversation.Session, error) {
	saved, err := r.client.SetFavorite(ctx, protocol.SetFavoriteRequest{
		SessionID: sessionID, Preferences: protocol.Preferences{Version: version, Favorite: favorite},
	}, r.commandOptions())
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	if saved == nil || saved.Version == "" || saved.Favorite != favorite {
		return conversation.Session{}, runtimeContractViolation("set favorite returned invalid preferences")
	}
	return r.refreshSession(ctx, sessionID, "favorite")
}

func (r *Connection) SetSessionDefaults(ctx context.Context, request protocol.SetSessionDefaultsRequest) (conversation.Session, error) {
	saved, err := r.client.SetSessionDefaults(ctx, request, r.commandOptions())
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	if saved == nil || saved.Version == "" {
		return conversation.Session{}, runtimeContractViolation("session defaults have no version")
	}
	return r.refreshSession(ctx, request.SessionID, "defaults")
}

func (r *Connection) refreshSession(ctx context.Context, sessionID, change string) (conversation.Session, error) {
	current, err := r.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: sessionID}, r.callOptions())
	if err != nil {
		return conversation.Session{}, fmt.Errorf("%s saved, refresh session: %w", change, classifyError(err))
	}
	if current == nil || current.ID != sessionID {
		return conversation.Session{}, runtimeContractViolation("session lookup did not return %q", sessionID)
	}
	return r.projectSession(ctx, *current)
}

func (r *Connection) UpdateSession(ctx context.Context, input conversation.UpdateSession) (conversation.Session, error) {
	if err := input.Validate(); err != nil {
		return conversation.Session{}, err
	}
	if input.Workspace != nil {
		if err := r.requireFeature(protocol.FeatureRelocate); err != nil {
			return conversation.Session{}, err
		}
	}
	request := protocol.UpdateSessionRequest{
		SessionID: input.SessionID, Version: input.Version,
		Title: input.Title,
	}
	if input.Workspace != nil {
		if *input.Workspace == "" {
			request.WorkspaceID = protocol.Clear[string]()
		} else {
			resolved, err := r.Resolve(ctx, *input.Workspace)
			if err != nil {
				return conversation.Session{}, err
			}
			request.WorkspaceID = protocol.Set(resolved.ID)
		}
	}
	updated, err := r.client.UpdateSession(ctx, request, r.commandOptions())
	return r.projectSessionResult(ctx, "update session", input.SessionID, updated, err)
}

func (r *Connection) ForkSession(ctx context.Context, input conversation.ForkSession, commandID authoring.CommandID) (conversation.Session, error) {
	options, err := r.originalCommandOptions(commandID)
	if err != nil {
		return conversation.Session{}, err
	}
	forked, err := r.client.ForkSession(ctx, protocol.ForkSessionRequest{
		SessionID: input.SessionID, FromRunID: input.FromRunID, Title: input.Title,
	}, options)
	return r.projectSessionResult(ctx, "fork session", "", forked, err)
}

func (r *Connection) projectSessionResult(ctx context.Context, operation, expectedID string, result *protocol.Session, err error) (conversation.Session, error) {
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	if result == nil {
		return conversation.Session{}, runtimeContractViolation("%s returned nil", operation)
	}
	if err := requireIdentity(operation, result.ID, expectedID); err != nil {
		return conversation.Session{}, err
	}
	return r.refreshSession(ctx, result.ID, operation)
}

func (r *Connection) DeleteSession(ctx context.Context, input conversation.DeleteSession) error {
	if err := input.Validate(); err != nil {
		return err
	}
	options, err := r.commandOptionsFor(input.CommandID)
	if err != nil {
		return err
	}
	request := protocol.DeleteSessionRequest{SessionKey: protocol.SessionKey{SessionID: input.SessionID, HistoryID: input.HistoryID}, Version: input.Version}
	if input.LatestRootID != "" {
		request.ExpectedLatestRootID = &input.LatestRootID
	}
	removed, err := r.client.DeleteSession(ctx, request, options)
	if err != nil {
		return classifyError(err)
	}
	if removed == nil || removed.ID != input.SessionID || removed.RemovedAt.IsZero() {
		return runtimeContractViolation("session deletion has no removal receipt for %q", input.SessionID)
	}
	return nil
}

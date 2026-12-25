package runtimebinding

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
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
		Activity:  query.Status,
	}
	if query.Workspace != "" {
		resolved, err := r.Resolve(ctx, query.Workspace)
		if err != nil {
			return conversation.SessionPage{}, err
		}
		request.WorkspaceID = resolved.ID
	}
	page, err := r.client.ListSessions(ctx, request)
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
		Workspace: bound, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt, LastActivityAt: value.LastActivityAt,
		Favorite: value.Favorite, Version: value.Version,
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
	session.Start, session.Unresolved = value.Current.Start, value.Current.Unresolved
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
	created, err := r.submit(ctx, "sessions.create", request, r.client.CreateSession)
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	if created == nil || created.ID == "" {
		return conversation.Session{}, runtimeContractViolation("create session returned no identity")
	}
	return r.projectSession(ctx, *created)
}

func (r *Connection) SetFavorite(ctx context.Context, sessionID, version string, favorite bool) (conversation.Session, error) {
	saved, err := r.submit(ctx, "sessions.setFavorite", protocol.SetFavoriteRequest{
		SessionID: sessionID, Preferences: protocol.Preferences{Version: version, Favorite: favorite},
	}, r.client.SetFavorite)
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	if saved == nil || saved.Version == "" || saved.Favorite != favorite {
		return conversation.Session{}, runtimeContractViolation("set favorite returned invalid preferences")
	}
	return r.refreshSession(ctx, sessionID, "favorite")
}

// AcknowledgeEffects lets the Session go on without knowing what its unresolved
// actions did.
func (r *Connection) AcknowledgeEffects(ctx context.Context, session conversation.Session) (conversation.Session, error) {
	request := protocol.AcknowledgeEffectsRequest{SessionKey: session.Key()}
	for _, effect := range session.Unresolved {
		request.EffectIDs = append(request.EffectIDs, effect.ID)
	}
	if _, err := r.submit(ctx, "sessions.acknowledgeEffects", request, r.client.AcknowledgeEffects); err != nil {
		return conversation.Session{}, classifyError(err)
	}
	return r.refreshSession(ctx, session.ID, "acknowledgement")
}

func (r *Connection) SetSessionDefaults(ctx context.Context, request protocol.SetSessionDefaultsRequest) (conversation.Session, error) {
	saved, err := r.submit(ctx, "sessions.setDefaults", request, r.client.SetSessionDefaults)
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	if saved == nil || saved.Version == "" {
		return conversation.Session{}, runtimeContractViolation("session defaults have no version")
	}
	return r.refreshSession(ctx, request.SessionID, "defaults")
}

func (r *Connection) refreshSession(ctx context.Context, sessionID, change string) (conversation.Session, error) {
	current, err := r.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: sessionID})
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
	updated, err := r.submit(ctx, "sessions.update", request, r.client.UpdateSession)
	return r.projectSessionResult(ctx, "update session", input.SessionID, updated, err)
}

func (r *Connection) PreviewFork(ctx context.Context, input conversation.ForkSession) (protocol.Preview, error) {
	info, err := r.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: input.SessionID})
	if err != nil {
		return protocol.Preview{}, classifyError(err)
	}
	source := info.Session
	boundary := protocol.Boundary{Position: protocol.BoundaryLatest}
	if input.FromRunID != "" {
		boundary = protocol.Boundary{Position: protocol.BoundaryThrough, RunID: input.FromRunID}
	}
	review, err := r.client.PreviewHistory(ctx, protocol.HistoryProposal{
		SessionKey: protocol.SessionKey{SessionID: source.ID, HistoryID: source.HistoryID},
		Boundary:   boundary, Kind: protocol.HistoryFork,
		Destination: &protocol.SessionDestination{WorkspaceID: source.WorkspaceID, ProjectID: source.ProjectID, Title: input.Title, Isolated: new(source.Isolated)},
	})
	if err != nil {
		return protocol.Preview{}, classifyError(err)
	}
	return review.Preview, nil
}
func (r *Connection) ForkSession(ctx context.Context, approval protocol.Preview, commandID authoring.CommandID, mode mutation.Delivery) (conversation.Session, error) {
	options, err := r.originalCommandOptions(commandID)
	if err != nil {
		return conversation.Session{}, err
	}
	forked, err := r.deliver(ctx, mode, "history.fork", options, func() (*protocol.Forked, error) {
		return r.client.ForkHistory(ctx, protocol.Confirmation{Preview: approval}, options)
	})
	if err != nil {
		return conversation.Session{}, err
	}
	return r.refreshSession(ctx, forked.Session.ID, "fork session")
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

func (r *Connection) DeleteSession(ctx context.Context, input conversation.DeleteSession, mode mutation.Delivery) error {
	if err := input.Validate(); err != nil {
		return err
	}
	options, err := r.originalCommandOptions(input.CommandID)
	if err != nil {
		return err
	}
	request := protocol.DeleteSessionRequest{SessionKey: protocol.SessionKey{SessionID: input.SessionID, HistoryID: input.HistoryID}, Version: input.Version}
	if input.LatestRootID != "" {
		request.ExpectedLatestRootID = &input.LatestRootID
	}
	removed, err := r.deliver(ctx, mode, "sessions.delete", options, func() (*protocol.Removed, error) { return r.client.DeleteSession(ctx, request, options) })
	if err != nil {
		return err
	}
	if removed == nil || removed.ID != input.SessionID || removed.RemovedAt.IsZero() {
		return runtimeContractViolation("session deletion has no removal receipt for %q", input.SessionID)
	}
	return nil
}

package runtimebinding

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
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
	return conversation.Session{SessionInfo: protocol.SessionInfo{SessionCard: value}, Workspace: bound}
}

func (r *Connection) CreateSession(ctx context.Context, workspacePath string) (protocol.Session, error) {
	var request protocol.CreateSessionRequest
	if workspacePath != "" {
		resolved, err := r.Resolve(ctx, workspacePath)
		if err != nil {
			return protocol.Session{}, err
		}
		request.WorkspaceID = resolved.ID
	}
	created, err := r.submit(ctx, "sessions.create", request, r.client.CreateSession)
	if err != nil {
		return protocol.Session{}, err
	}
	if created == nil || created.ID == "" {
		return protocol.Session{}, runtimeContractViolation("create session returned no identity")
	}
	return created.Session, nil
}

func (r *Connection) SetFavorite(ctx context.Context, request protocol.SetFavoriteRequest) (protocol.Preferences, error) {
	saved, err := r.change(ctx, "sessions.setFavorite", request.SessionID, request, r.client.SetFavorite)
	if err != nil {
		return protocol.Preferences{}, err
	}
	if saved == nil || saved.Version == "" || saved.Favorite != request.Favorite {
		return protocol.Preferences{}, runtimeContractViolation("set favorite returned invalid preferences")
	}
	return *saved, nil
}

// AcknowledgeEffects lets the Session go on without knowing what its unresolved
// actions did.
func (r *Connection) AcknowledgeEffects(ctx context.Context, session conversation.Session) error {
	request := protocol.AcknowledgeEffectsRequest{SessionKey: session.Key()}
	for _, effect := range session.Current.Unresolved {
		request.EffectIDs = append(request.EffectIDs, effect.ID)
	}
	_, err := r.submit(ctx, "sessions.acknowledgeEffects", request, r.client.AcknowledgeEffects)
	return err
}

func (r *Connection) SetSessionDefaults(ctx context.Context, request protocol.SetSessionDefaultsRequest) (protocol.SessionDefaults, error) {
	saved, err := r.change(ctx, "sessions.setDefaults", request.SessionID, request, r.client.SetSessionDefaults)
	if err != nil {
		return protocol.SessionDefaults{}, err
	}
	if saved == nil || saved.Version == "" {
		return protocol.SessionDefaults{}, runtimeContractViolation("session defaults have no version")
	}
	return *saved, nil
}

func (r *Connection) sessionInfo(ctx context.Context, id string) (*protocol.SessionInfo, error) {
	current, err := r.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: id})
	if err != nil {
		return nil, err
	}
	if current == nil || current.ID != id {
		return nil, runtimeContractViolation("session lookup did not return %q", id)
	}
	return current, nil
}

// Activity belongs to the Session. Its workspace need not be reachable.
func (r *Connection) ReadSessionCard(ctx context.Context, id string) (protocol.SessionCard, error) {
	current, err := r.sessionInfo(ctx, id)
	if err != nil {
		return protocol.SessionCard{}, classifyError(err)
	}
	return current.SessionCard, nil
}

func (r *Connection) ReadSessionInfo(ctx context.Context, sessionID string) (conversation.Session, error) {
	current, err := r.sessionInfo(ctx, sessionID)
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	bound, err := r.sessionWorkspace(ctx, current.WorkspaceID)
	if err != nil {
		return conversation.Session{}, err
	}
	return conversation.Session{SessionInfo: *current, Workspace: bound}, nil
}

func (r *Connection) UpdateSession(ctx context.Context, input conversation.UpdateSession) (protocol.Session, error) {
	if err := input.Validate(); err != nil {
		return protocol.Session{}, err
	}
	if input.Workspace != nil {
		if err := r.requireFeature(protocol.FeatureRelocate); err != nil {
			return protocol.Session{}, err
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
				return protocol.Session{}, err
			}
			request.WorkspaceID = protocol.Set(resolved.ID)
		}
	}
	updated, err := r.change(ctx, "sessions.update", input.SessionID, request, r.client.UpdateSession)
	if err != nil {
		return protocol.Session{}, err
	}
	return sessionReceipt("update session", input.SessionID, updated)
}

func (r *Connection) ForkSession(ctx context.Context, input conversation.ForkSession) (protocol.Session, error) {
	return r.fork(ctx, input, nil)
}

func (r *Connection) ForkFromSession(ctx context.Context, source protocol.Session, through, title string) (protocol.Session, error) {
	input := conversation.ForkSession{SessionID: source.ID, FromRunID: through, Title: title}
	return r.fork(ctx, input, &source)
}

func (r *Connection) fork(ctx context.Context, input conversation.ForkSession, source *protocol.Session) (protocol.Session, error) {
	if err := input.Validate(); err != nil {
		return protocol.Session{}, err
	}
	const method = "history.fork"
	forked, err := r.carryOut(ctx, journal.Write{Method: method, Action: input}, r.delivery(func(ctx context.Context, options protocol.CommandOptions) (*protocol.Forked, error) {
		preview, err := r.previewFork(ctx, input, source)
		if err != nil {
			return nil, err
		}
		return r.client.ForkHistory(ctx, protocol.Confirmation{Preview: preview}, options)
	}, resultOf[protocol.Forked](method)))
	if err != nil {
		return protocol.Session{}, err
	}
	return sessionReceipt("fork session", "", &forked.Session)
}

func (r *Connection) previewFork(ctx context.Context, input conversation.ForkSession, source *protocol.Session) (protocol.Preview, error) {
	// Only a command by ID has no observed source. Resolve it after the journal
	// has had a chance to recover an earlier fork, even if its source is gone.
	if source == nil {
		info, err := r.sessionInfo(ctx, input.SessionID)
		if err != nil {
			return protocol.Preview{}, err
		}
		source = &info.Session
	}
	boundary := protocol.Boundary{Position: protocol.BoundaryLatest}
	if input.FromRunID != "" {
		boundary = protocol.Boundary{Position: protocol.BoundaryThrough, RunID: input.FromRunID}
	}
	review, err := r.client.PreviewHistory(ctx, protocol.HistoryProposal{
		SessionKey: source.Key(),
		Boundary:   boundary, Kind: protocol.HistoryFork,
		Destination: &protocol.SessionDestination{WorkspaceID: source.WorkspaceID, ProjectID: source.ProjectID, Title: input.Title, Isolated: new(source.Isolated)},
	})
	if err != nil {
		return protocol.Preview{}, err
	}
	return review.Preview, nil
}

func sessionReceipt(operation, expectedID string, value *protocol.Session) (protocol.Session, error) {
	if value == nil {
		return protocol.Session{}, runtimeContractViolation("%s returned nil", operation)
	}
	if err := requireIdentity(operation, value.ID, expectedID); err != nil {
		return protocol.Session{}, err
	}
	return *value, nil
}

const deleteSession = "sessions.delete"

func (r *Connection) deletion(input conversation.DeleteSession) mutation.Delivery[*protocol.Removed] {
	request := protocol.DeleteSessionRequest{SessionKey: protocol.SessionKey{SessionID: input.SessionID, HistoryID: input.HistoryID}, Version: input.Version}
	if input.LatestRootID != "" {
		request.ExpectedLatestRootID = &input.LatestRootID
	}
	return r.command(deleteSession, request, r.client.DeleteSession)
}

// DeleteSession has nothing left to do for a session that is already gone.
func (r *Connection) DeleteSession(ctx context.Context, input conversation.DeleteSession) error {
	if err := input.Validate(); err != nil {
		return err
	}
	_, err := r.carryOut(ctx, journal.Write{Method: deleteSession, Action: input.SessionID}, r.deletion(input))
	if errors.Is(err, conversation.ErrNotFound) {
		return nil
	}
	return err
}

// SettleDeletion keeps an earlier deletion without an answer from taking the
// session away later. It reports whether that deletion took effect.
func (r *Connection) SettleDeletion(ctx context.Context, sessionID string) (bool, error) {
	commands, err := r.Journal()
	if err != nil {
		return false, err
	}
	earlier, err := commands.Find(deleteSession, sessionID)
	if err != nil || earlier == nil {
		return false, err
	}
	_, err = commands.Withdraw(ctx, *earlier, r.deletion(conversation.DeleteSession{SessionID: sessionID}).Settlement)
	if !mutation.Ended(err) {
		return false, err
	}
	return mutation.Done(err), nil
}

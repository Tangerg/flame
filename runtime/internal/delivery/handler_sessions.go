package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	projectdomain "github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func wireSessionErr(err error) error {
	if errors.Is(err, session.ErrNotFound) {
		return protocol.ErrSessionNotFound
	}
	if errors.Is(err, projectdomain.ErrNotFound) || errors.Is(err, session.ErrBindingInvalid) {
		return protocol.ErrBindingInvalid
	}
	if errors.Is(err, session.ErrBindingLocked) {
		return protocol.ErrBindingLocked
	}
	if errors.Is(err, session.ErrTitleRequired) {
		return protocol.NewFailure(protocol.ErrInvalidParams, "title must not be empty", err)
	}
	if wired, ok := workspaceFailure(err); ok {
		return wired
	}
	if errors.Is(err, session.ErrRevisionConflict) {
		return protocol.NewFailure(protocol.ErrRevisionConflict, "the session changed after it was read", err)
	}
	if unavailable := modelSelectionProblem(err); unavailable != nil {
		return unavailable
	}
	if flamemodel.IsInvalid(err) {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return wirePluginError(err)
}

func (s *Handler) ListSessions(ctx context.Context, q protocol.ListSessionsRequest) (*protocol.Page[protocol.SessionCard], error) {
	limit, err := pagination.PageSize(q.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	filter := session.AllCatalogEntries()
	project, err := wireIdentity("projectId", q.ProjectID, identity.ParseOptionalProject)
	if err != nil {
		return nil, err
	}
	if q.Search != "" || q.IDPrefix != "" || q.WorkspaceID != "" || !project.IsZero() || q.Favorite != nil || q.Activity != "" || q.HasFailedChild != nil {
		filter, err = session.NewCatalogFilter(session.CatalogCriteria{
			Search: q.Search, IDPrefix: q.IDPrefix, WorkspaceID: q.WorkspaceID, Project: project,
			Favorite: q.Favorite, Activity: session.Activity(q.Activity), HasFailedChild: q.HasFailedChild,
		})
		if err != nil {
			return nil, protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
		}
	}
	page, err := s.sessions.ListPage(ctx, filter, q.Cursor, limit, s.runStreams.ControlState)
	if err != nil {
		return nil, wirePageError(err)
	}
	data := make([]protocol.SessionCard, 0, len(page.Rows))
	for _, view := range page.Rows {
		data = append(data, presentCard(view))
	}
	return protocol.NewPageWithCursor(data, page.NextCursor), nil
}

func (s *Handler) GetSession(ctx context.Context, id string) (*protocol.SessionInfo, error) {
	sessionID, err := sessionParameter(id)
	if err != nil {
		return nil, err
	}
	view, err := s.sessions.Info(ctx, sessionID)
	if err != nil {
		return nil, wireSessionErr(err)
	}
	return s.presentInfo(ctx, view)
}

func (s *Handler) GetSessionSnapshot(ctx context.Context, in protocol.GetSessionSnapshotRequest) (*protocol.SessionView, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	window, err := s.itemWindow(ctx, in.ItemLimit, in.ItemBytes)
	if err != nil {
		return nil, err
	}
	view, err := s.queries.View(ctx, id, s.includeChildren(ctx, in.IncludeChildren), window.limit, window.consume)
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	info, err := s.presentInfo(ctx, view.Info)
	if err != nil {
		return nil, err
	}
	requests, err := s.presentRequestPage(ctx, view.Requests)
	if err != nil {
		return nil, err
	}
	out := &protocol.SessionView{Info: *info, Items: *window.page(view.NextItems), Inputs: *presentInputPage(view.Inputs), Requests: *requests}
	out.Cursor, err = s.views.position(ctx, in, out)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Handler) CreateSession(ctx context.Context, in protocol.CreateSessionRequest) (*protocol.SessionInfo, error) {
	var saved sessions.Info
	if err := s.createSession(ctx, in, operation.DirectReply(&saved)); err != nil {
		return nil, err
	}
	return s.presentInfo(ctx, saved)
}

func (s *Handler) commitCreateSession(ctx context.Context, in protocol.CreateSessionRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved sessions.Info) ([]byte, error) {
		info, err := s.presentInfo(ctx, saved)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, info)
	})
	return outcome.settleRefusal(ctx, s.createSession(ctx, in, reply))
}

func (s *Handler) createSession(ctx context.Context, in protocol.CreateSessionRequest, complete operation.Reply[sessions.Info]) error {
	draft, err := s.sessionDraft(ctx, in)
	if err != nil {
		return err
	}
	return wireSessionErr(s.sessions.Create(ctx, draft, complete))
}

func (s *Handler) sessionDraft(ctx context.Context, in protocol.CreateSessionRequest) (session.Draft, error) {
	project, err := wireIdentity("projectId", in.ProjectID, identity.ParseOptionalProject)
	if err != nil {
		return session.Draft{}, err
	}
	bound, err := s.sessionWorkspace(ctx, in.WorkspaceID, in.Isolated)
	if err != nil {
		return session.Draft{}, err
	}
	return session.Draft{Title: in.Title, Workspace: bound, Project: project, Isolated: in.Isolated}, nil
}

func (s *Handler) DeleteSession(ctx context.Context, in protocol.DeleteSessionRequest) (*protocol.Removed, error) {
	var saved sessions.Removal
	if err := s.deleteSession(ctx, in, operation.DirectReply(&saved)); err != nil {
		return nil, err
	}
	return presentRemoval(saved), nil
}

func presentRemoval(saved sessions.Removal) *protocol.Removed {
	return &protocol.Removed{ID: saved.ID.String(), RemovedAt: saved.RemovedAt}
}

func (s *Handler) deleteSession(ctx context.Context, in protocol.DeleteSessionRequest, complete operation.Reply[sessions.Removal]) error {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	if in.Version == "" || in.HistoryID == "" {
		return protocol.ErrInvalidParams
	}
	target := sessions.DeleteTarget{SessionID: id, HistoryID: in.HistoryID, Version: in.Version}
	if in.ExpectedLatestRootID != nil {
		target.LatestRootID, err = wireIdentity("expectedLatestRootId", *in.ExpectedLatestRootID, identity.ParseRun)
		if err != nil {
			return err
		}
	}
	err = s.sessions.DeleteSession(ctx, target, complete)
	if errors.Is(err, sessions.ErrMaintenancePending) {
		return protocol.ErrMaintenancePending
	}
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return protocol.ErrHistoryChanged
	}
	return wireSessionMutationErr(err, id)
}

func (s *Handler) commitDeleteSession(ctx context.Context, in protocol.DeleteSessionRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved sessions.Removal) ([]byte, error) {
		return encodeAtomicResult(outcome.method, presentRemoval(saved))
	})
	return outcome.settleRefusal(ctx, s.deleteSession(ctx, in, reply))
}

func (s *Handler) UpdateSession(ctx context.Context, in protocol.UpdateSessionRequest) (*protocol.Session, error) {
	return completeSessionView(func(complete operation.Reply[sessions.CatalogEntry]) error {
		return s.updateSession(ctx, in, complete)
	})
}

func presentDefaults(value session.Defaults) protocol.SessionDefaults {
	defaults := protocol.SessionDefaults{Version: value.Version, MaxModelCalls: value.MaxModelCalls}
	if choice := value.Selection; choice.Configured() {
		defaults.Model = &protocol.SessionModel{Provider: choice.Provider(), Model: choice.Model(), ReasoningEffort: choice.ReasoningEffort()}
	}
	return defaults
}

func (s *Handler) commitSessionDefaults(ctx context.Context, in protocol.SetSessionDefaultsRequest, outcome atomicOutcome) error {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return outcome.settleRefusal(ctx, err)
	}
	var choice *flamemodel.Selection
	if model, present := in.Model.Get(); present {
		choice = new(flamemodel.Selection)
		if model != nil {
			selected, err := flamemodel.NewWithReasoningEffort(model.Provider, model.Model, model.ReasoningEffort)
			if err != nil || !selected.Configured() {
				return outcome.settleRefusal(ctx, protocol.ErrInvalidParams)
			}
			choice = &selected
		}
	}
	var limit *int64
	if value, present := in.MaxModelCalls.Get(); present {
		if value == nil {
			limit = new(int64)
		} else {
			if *value <= 0 {
				return outcome.settleRefusal(ctx, protocol.ErrInvalidParams)
			}
			limit = value
		}
	}
	reply := atomicReply(outcome.complete, func(saved session.Defaults) ([]byte, error) {
		value := presentDefaults(saved)
		return encodeAtomicResult(outcome.method, &value)
	})
	err = s.sessions.SetDefaults(ctx, id, in.Version, choice, limit, reply)
	if errors.Is(err, session.ErrInvalid) {
		return outcome.settleRefusal(ctx, protocol.ErrInvalidParams)
	}
	return outcome.settleRefusal(ctx, wireSessionMutationErr(err, id))
}

func (s *Handler) commitFavorite(ctx context.Context, in protocol.SetFavoriteRequest, outcome atomicOutcome) error {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return outcome.settleRefusal(ctx, err)
	}
	reply := atomicReply(outcome.complete, func(saved sessions.Preferences) ([]byte, error) {
		preferences := protocol.Preferences(saved)
		return encodeAtomicResult(outcome.method, &preferences)
	})
	err = s.sessions.SetFavorite(ctx, id, sessions.Preferences(in.Preferences), reply)
	return outcome.settleRefusal(ctx, wireSessionMutationErr(err, id))
}

func (s *Handler) commitUpdateSession(ctx context.Context, in protocol.UpdateSessionRequest, outcome atomicOutcome) error {
	return outcome.settleRefusal(ctx, s.updateSession(ctx, in, outcome.sessionView()))
}

func (s *Handler) updateSession(ctx context.Context, in protocol.UpdateSessionRequest, complete operation.Reply[sessions.CatalogEntry]) error {
	sessionID, parseErr := sessionParameter(in.SessionID)
	if parseErr != nil {
		return parseErr
	}
	patch := sessions.Patch{Title: in.Title, Version: in.Version, Isolated: in.Isolated}
	if in.Isolated != nil && *in.Isolated && !s.features.isolation {
		return protocol.ErrIsolationUnavailable
	}
	if id, present := in.WorkspaceID.Get(); present {
		var bound session.Workspace
		if id != nil {
			if *id == "" {
				return protocol.ErrInvalidParams
			}
			observed, err := s.sessionWorkspace(ctx, *id, false)
			if err != nil {
				return err
			}
			bound = observed
		}
		patch.Workspace = &bound
	}
	if id, present := in.ProjectID.Get(); present {
		var project identity.ProjectID
		if id != nil {
			parsed, err := wireIdentity("projectId", *id, identity.ParseProject)
			if err != nil {
				return err
			}
			project = parsed
		}
		patch.Project = &project
	}
	if patch.Title == nil && patch.Workspace == nil && patch.Project == nil && patch.Isolated == nil {
		return protocol.ErrInvalidParams
	}
	err := s.sessions.Update(ctx, sessionID, patch, complete)
	if errors.Is(err, rundomain.ErrSessionBusy) {
		return protocol.ErrBindingLocked
	}
	return wireSessionMutationErr(err, sessionID)
}

func (s *Handler) sessionWorkspace(ctx context.Context, id string, isolated bool) (session.Workspace, error) {
	if isolated && !s.features.isolation {
		return session.Workspace{}, protocol.ErrIsolationUnavailable
	}
	bound, err := s.workspaceDiscovery.Require(ctx, id)
	if err != nil {
		if errors.Is(wireWorkspaceError(err), protocol.ErrPathForbidden) {
			return session.Workspace{}, protocol.ErrWorkspaceUnavailable
		}
		return session.Workspace{}, wireWorkspaceError(err)
	}
	return bound, nil
}

func completeSessionView(command func(operation.Reply[sessions.CatalogEntry]) error) (*protocol.Session, error) {
	var view sessions.CatalogEntry
	if err := command(operation.DirectReply(&view)); err != nil {
		return nil, err
	}
	presented := presentSession(view)
	return &presented, nil
}

func wireSessionMutationErr(err error, sessionID identity.SessionID) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, rundomain.ErrSessionBusy) {
		return protocol.NewFailure(protocol.ErrSessionBusy, fmt.Sprintf("session %q is busy", sessionID), err)
	}
	return wireSessionErr(err)
}

func presentSession(entry sessions.CatalogEntry) protocol.Session {
	value := entry.Session
	return protocol.Session{
		ID: value.ID().String(), HistoryID: entry.HistoryID, Version: entry.Version(), Title: value.Title(),
		WorkspaceID: value.Workspace().ID(), ProjectID: value.Project().String(), Isolated: value.Isolated(),
		CreatedAt: value.CreatedAt(), UpdatedAt: value.UpdatedAt(), LastActivityAt: entry.LastActivityAt,
	}
}

func presentCard(entry sessions.CatalogEntry) protocol.SessionCard {
	card := protocol.SessionCard{Session: presentSession(entry), Favorite: entry.Preferences.Favorite, Activity: protocol.SessionStatus(entry.Activity), HasFailedChild: entry.HasFailedChild}
	if active := entry.ActiveRoot; active != nil {
		card.ActiveRootID = active.ID().String()
		card.OpenRequests = active.RequiredCount
	}
	if last := entry.LastRoot; last != nil {
		card.LastRootID = last.ID().String()
		card.LastRootOutcome = new(presentOutcome(last.Run))
	}
	return card
}

package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	projectdomain "github.com/Tangerg/flame/runtime/internal/domain/project"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func wireSessionErr(err error) error {
	if errors.Is(err, session.ErrNotFound) {
		return protocol.ErrNotFound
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
	if errors.Is(err, sessions.ErrUnresolvedHistory) {
		return protocol.NewFailure(protocol.ErrEffectUnresolved, "an action in this session may have taken effect; check it first", err)
	}
	if wired, ok := workspaceFailure(err); ok {
		return wired
	}
	if errors.Is(err, session.ErrRevisionConflict) {
		return protocol.NewFailure(protocol.ErrVersionConflict, "the session changed after it was read", err)
	}
	if unavailable := modelSelectionProblem(err); unavailable != nil {
		return unavailable
	}
	if flamemodel.IsInvalid(err) {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return dependencyError(err)
}

func (s *Handler) ListSessions(ctx context.Context, q protocol.ListSessionsRequest) (*protocol.Page[protocol.SessionCard], error) {
	limit, position, err := s.pageRequest(ctx, q.PageQuery)
	if err != nil {
		return nil, err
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
	page, err := s.sessions.ListPage(ctx, filter, position, limit, s.runStreams.ControlState)
	if err != nil {
		return nil, wirePageError(err)
	}
	data := make([]protocol.SessionCard, 0, len(page.Rows))
	for _, view := range page.Rows {
		data = append(data, presentCard(view))
	}
	return protocol.NewPageWithCursor(data, s.pageCursor(ctx, page.NextCursor)), nil
}

func (s *Handler) GetSession(ctx context.Context, in protocol.GetSessionRequest) (*protocol.SessionInfo, error) {
	sessionID, err := sessionParameter(in.SessionID)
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
	reader, err := s.viewReader(in)
	if err != nil {
		return nil, err
	}
	return reader.read(ctx)
}

func (s *Handler) viewReader(in protocol.GetSessionSnapshotRequest) (*viewReader, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	window, err := s.itemWindow(in.ItemLimit, in.ItemBytes)
	if err != nil {
		return nil, err
	}
	return &viewReader{sessionID: id, children: includeChildren(in.IncludeChildren), window: window}, nil
}

func (r *viewReader) read(ctx context.Context) (*protocol.SessionView, error) {
	s := r.window.handler
	// Older mutable items and changes have their own byte budget. Only
	// the opening page can stop at the first item that does not fit.
	page, extra := r.window, r.window
	read, err := s.queries.View(ctx, r.sessionID, r.children, r.position, page.limit, page.consume(ctx), func(row sessions.ItemRecord) error {
		return extra.add(ctx, row)
	})
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	shown := extra.items
	if len(page.items) > 0 {
		shown = append(page.items, shown...)
	}
	slices.SortFunc(shown, func(a, b protocol.Item) int { return protocol.CompareItems(b, a) })
	info, err := s.presentInfo(ctx, read.Info)
	if err != nil {
		return nil, err
	}
	items, err := s.presentHistory(ctx, info.Key(), shown, read.HistoryPage)
	if err != nil {
		return nil, err
	}
	view := &protocol.SessionView{Info: *info, Items: *items, Requests: []protocol.Request{}}
	if len(read.Requests.Requests) > 0 {
		view.Requests, err = presentRequests(s.approvals, read.Requests, s.answerAction(ctx, read.Requests.Root))
	}
	r.position = new(read.Position)
	return view, err
}

func (s *Handler) commitCreateSession(ctx context.Context, in protocol.CreateSessionRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved sessions.Info) ([]byte, error) {
		info, err := s.presentInfo(ctx, saved)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, info)
	})
	draft, err := s.sessionDraft(ctx, in)
	if err != nil {
		return err
	}
	return wireSessionErr(s.sessions.Create(ctx, draft, reply))
}

func (s *Handler) sessionDraft(ctx context.Context, in protocol.CreateSessionRequest) (session.Draft, error) {
	draft, err := s.sessionDestination(ctx, in.SessionDestination)
	if err != nil || in.Model == nil {
		return draft, err
	}
	draft.Selection, err = selectionFromWire(*in.Model)
	return draft, err
}

func (s *Handler) sessionDestination(ctx context.Context, in protocol.SessionDestination) (session.Draft, error) {
	project, err := wireIdentity("projectId", in.ProjectID, identity.ParseOptionalProject)
	if err != nil {
		return session.Draft{}, err
	}
	isolated := in.Isolated != nil && *in.Isolated
	bound, err := s.sessionWorkspace(ctx, in.WorkspaceID, isolated)
	if err != nil {
		return session.Draft{}, err
	}
	return session.Draft{Title: in.Title, Workspace: bound, Project: project, Isolated: isolated}, nil
}

func presentRemoval(saved sessions.Removal) *protocol.Removed {
	return &protocol.Removed{ID: saved.ID.String(), RemovedAt: saved.RemovedAt}
}

func (s *Handler) commitDeleteSession(ctx context.Context, in protocol.DeleteSessionRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved sessions.Removal) ([]byte, error) {
		return encodeAtomicResult(outcome.method, presentRemoval(saved))
	})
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
	err = s.sessions.DeleteSession(ctx, target, reply)
	if errors.Is(err, sessions.ErrMaintenancePending) {
		return protocol.ErrMaintenancePending
	}
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return protocol.ErrHistoryChanged
	}
	return wireSessionMutationErr(err, id)
}

func presentDefaults(value session.Defaults) protocol.SessionDefaults {
	defaults := protocol.SessionDefaults{Version: value.Version, MaxModelCalls: value.MaxModelCalls}
	if choice := value.Selection; choice.Configured() {
		defaults.Model = new(presentSessionModel(choice))
	}
	return defaults
}

func (s *Handler) commitSessionDefaults(ctx context.Context, in protocol.SetSessionDefaultsRequest, outcome atomicOutcome) error {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	var choice *flamemodel.Selection
	if model, present := in.Model.Get(); present {
		choice = new(flamemodel.Selection)
		if model != nil {
			selected, err := selectionFromWire(*model)
			if err != nil {
				return err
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
				return protocol.ErrInvalidParams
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
		return protocol.ErrInvalidParams
	}
	return wireSessionMutationErr(err, id)
}

func (s *Handler) commitFavorite(ctx context.Context, in protocol.SetFavoriteRequest, outcome atomicOutcome) error {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	reply := atomicReply(outcome.complete, func(saved sessions.Preferences) ([]byte, error) {
		preferences := protocol.Preferences(saved)
		return encodeAtomicResult(outcome.method, &preferences)
	})
	err = s.sessions.SetFavorite(ctx, id, sessions.Preferences(in.Preferences), reply)
	return wireSessionMutationErr(err, id)
}

func (s *Handler) commitUpdateSession(ctx context.Context, in protocol.UpdateSessionRequest, outcome atomicOutcome) error {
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
			if errors.Is(err, protocol.ErrWorkspaceUnavailable) {
				return protocol.ErrBindingInvalid
			}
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
	err := s.sessions.Update(ctx, sessionID, patch, outcome.sessionView())
	if errors.Is(err, rundomain.ErrSessionBusy) {
		return protocol.ErrBindingLocked
	}
	err = wireSessionErr(err)
	if errors.Is(err, protocol.ErrWorkspaceUnavailable) {
		return protocol.ErrBindingInvalid
	}
	return err
}

func (s *Handler) sessionWorkspace(ctx context.Context, id string, isolated bool) (session.Workspace, error) {
	if isolated && !s.features.isolation {
		return session.Workspace{}, protocol.ErrIsolationUnavailable
	}
	bound, err := s.workspaceDiscovery.Require(ctx, id)
	return bound, wireWorkspaceError(workspaceTargetError(err, protocol.ErrWorkspaceUnavailable))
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
	card := protocol.SessionCard{Session: presentSession(entry), Preferences: protocol.Preferences(entry.Preferences), Activity: protocol.SessionStatus(entry.Activity), HasFailedChild: entry.HasFailedChild}
	if active := entry.ActiveRoot; active != nil {
		card.ActiveRootID = active.ID().String()
		card.OpenRequests = entry.OpenRequests
	}
	if last := entry.LastRoot; last != nil {
		card.LastRootID = last.ID().String()
		card.LastRootOutcome = new(presentOutcome(*last))
	}
	return card
}

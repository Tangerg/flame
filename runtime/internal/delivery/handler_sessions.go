package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func wireSessionError(err error) error {
	if errors.Is(err, session.ErrNotFound) {
		return protocol.ErrNotFound
	}
	if errors.Is(err, project.ErrNotFound) || errors.Is(err, session.ErrBindingInvalid) {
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
	if unusable, known := workspaceFailure(err); known {
		return unusable
	}
	if errors.Is(err, session.ErrRevisionConflict) {
		return protocol.NewFailure(protocol.ErrVersionConflict, "the session changed after it was read", err)
	}
	if unavailable, known := modelSelectionFailure(err); known {
		return unavailable
	}
	if flamemodel.IsInvalid(err) {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return wireDependencyError(err)
}

func (h *handler) ListSessions(ctx context.Context, q protocol.ListSessionsRequest) (*protocol.Page[protocol.SessionCard], error) {
	limit, position, err := h.pageRequest(ctx, q.PageQuery)
	if err != nil {
		return nil, err
	}
	projectID, err := wireIdentity("projectId", q.ProjectID, identity.ParseOptionalProject)
	if err != nil {
		return nil, err
	}
	search, err := session.NormalizeCatalogText(strings.TrimSpace(q.Search))
	if err != nil || q.Search != "" && search == "" {
		return nil, protocol.NewFailure(protocol.ErrInvalidParams, "search must contain non-blank text without NUL", err)
	}
	filter := sessions.CatalogFilter{
		Search: search, IDPrefix: q.IDPrefix, WorkspaceID: q.WorkspaceID, Project: projectID,
		Favorite: q.Favorite, Activity: sessions.Activity(q.Activity), HasFailedChild: q.HasFailedChild,
	}
	page, err := h.Sessions.ListPage(ctx, filter, position, limit, h.RunStreams.RootControlState)
	if err != nil {
		return nil, wirePageError(err)
	}
	data := make([]protocol.SessionCard, 0, len(page.Rows))
	for _, view := range page.Rows {
		data = append(data, presentCard(view))
	}
	return protocol.NewPageWithCursor(data, h.pageCursor(ctx, page.NextCursor)), nil
}

func (h *handler) GetSession(ctx context.Context, in protocol.GetSessionRequest) (*protocol.SessionInfo, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	view, err := h.Sessions.Info(ctx, sessionID)
	if err != nil {
		return nil, wireSessionError(err)
	}
	return h.presentInfo(ctx, view, h.RunStreams.RootControlState)
}

func (h *handler) GetSessionSnapshot(ctx context.Context, in protocol.GetSessionSnapshotRequest) (*protocol.SessionView, error) {
	reader, err := h.viewReader(in)
	if err != nil {
		return nil, err
	}
	return reader.read(ctx)
}

func (h *handler) viewReader(in protocol.GetSessionSnapshotRequest) (*viewReader, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	root, err := wireIdentity("rootRunId", in.RootRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	window, err := h.itemWindow(in.ItemLimit, in.ItemBytes)
	if err != nil {
		return nil, err
	}
	return &viewReader{sessionID: id, rootRunID: root, children: includeChildren(in.IncludeChildren), window: window}, nil
}

func (r *viewReader) read(ctx context.Context) (*protocol.SessionView, error) {
	s := r.window.handler
	// Older mutable items and changes have their own byte budget. Only
	// the opening page can stop at the first item that does not fit.
	page, extra := r.window, r.window
	read, err := s.Queries.View(ctx, sessions.ViewRequest{
		SessionID: r.sessionID, RootRunID: r.rootRunID, IncludeChildren: r.children, Since: r.position,
		Limit: page.limit, Consume: page.consume(ctx),
		Include: func(row sessions.ItemRecord) error { return extra.add(ctx, row) },
	})
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	shown := extra.items
	if len(page.items) > 0 {
		shown = append(page.items, shown...)
	}
	slices.SortFunc(shown, func(a, b protocol.Item) int { return protocol.CompareItems(b, a) })
	controls := s.runControls(read.Runs)
	info, err := s.presentInfo(ctx, read.Info, controls.root)
	if err != nil {
		return nil, err
	}
	items, err := s.presentHistory(ctx, info.Key(), shown, read.HistoryPage, controls)
	if err != nil {
		return nil, err
	}
	view := &protocol.SessionView{Info: *info, Items: *items, Requests: []protocol.Request{}}
	if waiting := read.Waiting; waiting != nil {
		answer := items.Runs[waiting.Index].Actions.Respond
		view.Requests, err = presentRequests(s.Approvals, waiting.Requests, answer)
	}
	r.position = new(read.Position)
	return view, err
}

func (h *handler) commitCreateSession(ctx context.Context, in protocol.CreateSessionRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved sessions.Info) ([]byte, error) {
		info, err := h.presentInfo(ctx, saved, h.RunStreams.RootControlState)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, info)
	})
	draft, err := h.sessionDraft(ctx, in)
	if err != nil {
		return err
	}
	return wireSessionError(h.Sessions.Create(ctx, draft, reply))
}

func (h *handler) sessionDraft(ctx context.Context, in protocol.CreateSessionRequest) (session.Draft, error) {
	draft, err := h.sessionDestination(ctx, in.SessionDestination)
	if err != nil || in.Model == nil {
		return draft, err
	}
	draft.Selection, err = selectionFromWire(*in.Model)
	return draft, err
}

func (h *handler) sessionDestination(ctx context.Context, in protocol.SessionDestination) (session.Draft, error) {
	projectID, err := wireIdentity("projectId", in.ProjectID, identity.ParseOptionalProject)
	if err != nil {
		return session.Draft{}, err
	}
	isolated := in.Isolated != nil && *in.Isolated
	bound, err := h.sessionWorkspace(ctx, in.WorkspaceID, isolated)
	if err != nil {
		return session.Draft{}, err
	}
	return session.Draft{Title: in.Title, Workspace: bound, Project: projectID, Isolated: isolated}, nil
}

func presentRemoval(saved sessions.Removal) *protocol.Removed {
	return &protocol.Removed{ID: saved.ID.String(), RemovedAt: saved.RemovedAt}
}

func (h *handler) commitDeleteSession(ctx context.Context, in protocol.DeleteSessionRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved sessions.Removal) ([]byte, error) {
		return encodeAtomicResult(outcome.method, presentRemoval(saved))
	})
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	target := sessions.DeleteTarget{SessionID: id, HistoryID: in.HistoryID, Version: in.Version}
	if in.ExpectedLatestRootID != nil {
		target.LatestRootID, err = wireIdentity("expectedLatestRootId", *in.ExpectedLatestRootID, identity.ParseRun)
		if err != nil {
			return err
		}
	}
	err = h.Sessions.DeleteSession(ctx, target, reply)
	if errors.Is(err, sessions.ErrMaintenancePending) {
		return protocol.ErrMaintenancePending
	}
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return protocol.ErrHistoryChanged
	}
	return wireSessionMutationError(err, id)
}

func presentDefaults(value session.Defaults) protocol.SessionDefaults {
	defaults := protocol.SessionDefaults{Version: value.Version, MaxModelCalls: value.MaxModelCalls}
	if choice := value.Selection; choice.Configured() {
		defaults.Model = new(presentSessionModel(choice))
	}
	return defaults
}

func (h *handler) commitSessionDefaults(ctx context.Context, in protocol.SetSessionDefaultsRequest, outcome atomicOutcome) error {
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
			limit = value
		}
	}
	reply := atomicReply(outcome.complete, func(saved session.Defaults) ([]byte, error) {
		value := presentDefaults(saved)
		return encodeAtomicResult(outcome.method, &value)
	})
	err = h.Sessions.SetDefaults(ctx, id, in.Version, choice, limit, reply)
	if errors.Is(err, session.ErrInvalid) {
		return protocol.ErrInvalidParams
	}
	return wireSessionMutationError(err, id)
}

func (h *handler) commitFavorite(ctx context.Context, in protocol.SetFavoriteRequest, outcome atomicOutcome) error {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	reply := atomicReply(outcome.complete, func(saved sessions.Preferences) ([]byte, error) {
		preferences := protocol.Preferences(saved)
		return encodeAtomicResult(outcome.method, &preferences)
	})
	err = h.Sessions.SetFavorite(ctx, id, sessions.Preferences(in.Preferences), reply)
	return wireSessionMutationError(err, id)
}

func (h *handler) commitUpdateSession(ctx context.Context, in protocol.UpdateSessionRequest, outcome atomicOutcome) error {
	sessionID, parseErr := sessionParameter(in.SessionID)
	if parseErr != nil {
		return parseErr
	}
	patch := sessions.Patch{Title: in.Title, Version: in.Version, Isolated: in.Isolated}
	if in.Isolated != nil && *in.Isolated && !h.IsolationAvailable {
		return protocol.ErrIsolationUnavailable
	}
	if id, present := in.WorkspaceID.Get(); present {
		var bound session.Workspace
		if id != nil {
			if *id == "" {
				return protocol.ErrInvalidParams
			}
			observed, err := h.sessionWorkspace(ctx, *id, false)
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
		var projectID identity.ProjectID
		if id != nil {
			parsed, err := wireIdentity("projectId", *id, identity.ParseProject)
			if err != nil {
				return err
			}
			projectID = parsed
		}
		patch.Project = &projectID
	}
	if patch.Title == nil && patch.Workspace == nil && patch.Project == nil && patch.Isolated == nil {
		return protocol.ErrInvalidParams
	}
	err := h.Sessions.Update(ctx, sessionID, patch, outcome.sessionView())
	if errors.Is(err, run.ErrSessionBusy) {
		return protocol.ErrBindingLocked
	}
	err = wireSessionError(err)
	if errors.Is(err, protocol.ErrWorkspaceUnavailable) {
		return protocol.ErrBindingInvalid
	}
	return err
}

func (h *handler) sessionWorkspace(ctx context.Context, id string, isolated bool) (session.Workspace, error) {
	if isolated && !h.IsolationAvailable {
		return session.Workspace{}, protocol.ErrIsolationUnavailable
	}
	bound, err := h.WorkspaceDiscovery.Require(ctx, id)
	return bound, wireWorkspaceError(wireWorkspaceTargetError(err, protocol.ErrWorkspaceUnavailable))
}

func wireSessionMutationError(err error, sessionID identity.SessionID) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, run.ErrSessionBusy) {
		return protocol.NewFailure(protocol.ErrSessionBusy, fmt.Sprintf("session %q is busy", sessionID), err)
	}
	return wireSessionError(err)
}

func presentSession(entry sessions.CatalogEntry) protocol.Session {
	value := entry.Session
	return protocol.Session{
		ID: value.ID().String(), HistoryID: entry.HistoryID, Version: entry.Version(), Title: value.Title(),
		WorkspaceID: value.Workspace().ID(), ProjectID: value.Project().String(), Isolated: value.Isolated(),
		CreatedAt: value.CreatedAt(), UpdatedAt: value.UpdatedAt(), LastActivityAt: entry.LastActivityAt,
	}
}

func presentCard(entry sessions.Card) protocol.SessionCard {
	card := protocol.SessionCard{
		Session:        presentSession(entry.CatalogEntry),
		Preferences:    protocol.Preferences(entry.Preferences),
		Defaults:       presentDefaults(entry.Session.Defaults()),
		Activity:       protocol.SessionStatus(entry.Activity),
		HasFailedChild: entry.HasFailedChild,
	}
	if active := entry.ActiveRoot; active != nil {
		card.ActiveRootID = active.ID.String()
		card.OpenRequests = entry.OpenRequests
	}
	if last := entry.LastRoot; last != nil {
		card.LastRoot = &protocol.SettledRoot{
			ID: last.ID.String(), Ordinal: strconv.FormatInt(last.Ordinal, 10),
			Outcome: presentEnding(last.Ending), Inherited: last.ID == entry.InheritedThrough,
		}
	}
	return card
}

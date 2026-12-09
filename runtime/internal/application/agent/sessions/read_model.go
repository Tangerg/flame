package sessions

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type Activity uint8

const (
	ActivityIdle Activity = iota
	ActivityWaiting
	ActivityRunning
)

type View struct {
	ID              identity.SessionID
	Title           string
	Workspace       workspaceapp.Info
	Project         identity.ProjectID
	Provider        string
	Model           string
	ReasoningEffort string
	RunOverview
	CreatedAt      time.Time
	UpdatedAt      time.Time
	LastActivityAt time.Time
	Favorite       bool
	Isolated       bool
	Revision       uint64
}

type RootOutcome struct {
	RunID      identity.RunID
	Type       runoutcome.Kind
	FinishedAt time.Time
}

type ChildFailure struct {
	RootOutcome
	RootRunID identity.RunID
	TaskLabel string
}

type RunOverview struct {
	Activity               Activity
	LatestRootRunUpdatedAt time.Time
	LastRootOutcome        *RootOutcome
	ChildFailures          []ChildFailure
}

type CatalogEntry struct {
	Session session.Session
	RunOverview
}

const viewPageNamespace = "sessions"

const viewPageLimit = 100

const catalogAnchorFields = 3

func catalogAnchorKey(entry CatalogEntry) []string {
	value := entry.Session
	key := [catalogAnchorFields]string{strconv.FormatBool(value.Favorite()), strconv.FormatInt(value.UpdatedAt().UnixNano(), 10), value.ID().String()}
	return key[:]
}

func parseCatalogAnchor(key []string) (*session.CatalogAnchor, error) {
	if len(key) == 0 {
		return nil, nil
	}
	if len(key) != catalogAnchorFields {
		return nil, pagination.ErrInvalidCursor
	}
	favorite, err := strconv.ParseBool(key[0])
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	updatedAtNanos, err := strconv.ParseInt(key[1], 10, 64)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	sessionID, err := identity.ParseSession(key[2])
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	anchor, err := session.NewCatalogAnchor(favorite, time.Unix(0, updatedAtNanos).UTC(), sessionID)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	return &anchor, nil
}

func (c *Coordinator) ListViewPage(
	ctx context.Context,
	filter session.CatalogFilter,
	cursor string,
	limit pagination.RequestedLimit,
) (pagination.Page[View], error) {
	if err := filter.Validate(); err != nil {
		return pagination.Page[View]{}, err
	}
	filterIdentity := filter.CursorIdentity()
	encodedAnchor, err := pagination.Decode(cursor, viewPageNamespace, filterIdentity)
	if err != nil {
		return pagination.Page[View]{}, err
	}
	after, err := parseCatalogAnchor(encodedAnchor)
	if err != nil {
		return pagination.Page[View]{}, err
	}
	size, err := limit.Resolve(viewPageLimit)
	if err != nil {
		return pagination.Page[View]{}, err
	}
	read, err := session.NewCatalogRead(filter, after, size+1)
	if err != nil {
		return pagination.Page[View]{}, err
	}
	values, err := c.sessions.ListPage(ctx, read)
	if err != nil {
		return pagination.Page[View]{}, err
	}
	bounded, err := pagination.PageOf(values, size, viewPageNamespace, filterIdentity, catalogAnchorKey)
	if err != nil {
		return pagination.Page[View]{}, err
	}
	views, err := c.views(bounded.Rows)
	if err != nil {
		return pagination.Page[View]{}, err
	}
	return pagination.Page[View]{Rows: views, NextCursor: bounded.NextCursor}, nil
}

func (c *Coordinator) View(ctx context.Context, id identity.SessionID) (View, error) {
	entry, err := c.sessions.CatalogEntry(ctx, id)
	if err != nil {
		return View{}, err
	}
	return c.view(entry)
}

func (c *Coordinator) views(values []CatalogEntry) ([]View, error) {
	views := make([]View, 0, len(values))
	inspections := make(map[string]workspaceapp.DirectoryInspection)
	for _, value := range values {
		path := value.Session.Workspace().Path()
		inspection, found := inspections[path]
		if !found {
			var err error
			inspection, err = c.inspectWorkspace(path)
			if err != nil {
				return nil, err
			}
			inspections[path] = inspection
		}
		views = append(views, sessionView(value, inspection))
	}
	return views, nil
}

func (c *Coordinator) view(entry CatalogEntry) (View, error) {
	inspection, err := c.inspectWorkspace(entry.Session.Workspace().Path())
	if err != nil {
		return View{}, err
	}
	return sessionView(entry, inspection), nil
}

func (c *Coordinator) inspectWorkspace(path string) (workspaceapp.DirectoryInspection, error) {
	inspection, err := c.paths.Inspect(path)
	if err != nil {
		return workspaceapp.DirectoryInspection{}, fmt.Errorf("sessions: inspect workspace %q: %w", path, err)
	}
	return inspection, nil
}

func sessionView(entry CatalogEntry, inspection workspaceapp.DirectoryInspection) View {
	value := entry.Session
	selection := value.Selection()
	lastActivityAt := value.UpdatedAt()
	if entry.LatestRootRunUpdatedAt.After(lastActivityAt) {
		lastActivityAt = entry.LatestRootRunUpdatedAt
	}
	return View{
		ID:              value.ID(),
		Title:           value.Title(),
		Workspace:       workspaceapp.Info{Path: value.Workspace().Path(), DirectoryInspection: inspection},
		Project:         value.Project(),
		Provider:        selection.Provider(),
		Model:           selection.Model(),
		ReasoningEffort: selection.ReasoningEffort(),
		RunOverview:     entry.RunOverview,
		CreatedAt:       value.CreatedAt(), UpdatedAt: value.UpdatedAt(),
		LastActivityAt: lastActivityAt,
		Favorite:       value.Favorite(), Isolated: value.Isolated(), Revision: value.Revision(),
	}
}

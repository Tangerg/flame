package sessions

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type Activity string

const (
	ActivityRunning Activity = "running"
	ActivityWaiting Activity = "waiting"
	activityIdle    Activity = "idle"
)

type View struct {
	ID              identity.SessionID
	Title           string
	Workspace       workspaceapp.Info
	Project         identity.ProjectID
	Provider        string
	Model           string
	ReasoningEffort string
	Activity        Activity
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Favorite        bool
	Isolated        bool
	Revision        uint64
}

type RunState struct {
	SessionID identity.SessionID
	State     run.State
}

// Read committed Run state so the observed activity follows the change notifications.
func (c *Coordinator) activities(ctx context.Context, sessionIDs []identity.SessionID) (map[identity.SessionID]Activity, error) {
	activities := make(map[identity.SessionID]Activity, len(sessionIDs))
	for _, id := range sessionIDs {
		activities[id] = activityIdle
	}
	states, err := c.runs.NonTerminalStates(ctx, sessionIDs)
	if err != nil {
		return nil, err
	}
	for _, state := range states {
		activities[state.SessionID] = activities[state.SessionID].with(state.State)
	}
	return activities, nil
}

func (a Activity) with(state run.State) Activity {
	switch state {
	case run.Running:
		return ActivityRunning
	case run.Waiting:
		if a == activityIdle {
			return ActivityWaiting
		}
	case run.Finished:
	}
	return a
}

const viewPageNamespace = "sessions"

const viewPageLimit = 100

const catalogAnchorFields = 3

func catalogAnchorKey(value session.Session) []string {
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
	views, err := c.views(ctx, bounded.Rows)
	if err != nil {
		return pagination.Page[View]{}, err
	}
	return pagination.Page[View]{Rows: views, NextCursor: bounded.NextCursor}, nil
}

func (c *Coordinator) View(ctx context.Context, id identity.SessionID) (View, error) {
	value, err := c.Get(ctx, id)
	if err != nil {
		return View{}, err
	}
	return c.viewForSession(ctx, value)
}

func (c *Coordinator) viewForSession(ctx context.Context, value session.Session) (View, error) {
	activities, err := c.activities(ctx, []identity.SessionID{value.ID()})
	if err != nil {
		return View{}, err
	}
	return c.view(value, activities[value.ID()])
}

func (c *Coordinator) views(ctx context.Context, values []session.Session) ([]View, error) {
	ids := make([]identity.SessionID, len(values))
	for index, value := range values {
		ids[index] = value.ID()
	}
	activities, err := c.activities(ctx, ids)
	if err != nil {
		return nil, err
	}
	views := make([]View, 0, len(values))
	inspections := make(map[string]workspaceapp.DirectoryInspection)
	for _, value := range values {
		path := value.Workspace().Path()
		inspection, found := inspections[path]
		if !found {
			inspection, err = c.inspectWorkspace(path)
			if err != nil {
				return nil, err
			}
			inspections[path] = inspection
		}
		views = append(views, sessionView(value, inspection, activities[value.ID()]))
	}
	return views, nil
}

func (c *Coordinator) view(value session.Session, activity Activity) (View, error) {
	inspection, err := c.inspectWorkspace(value.Workspace().Path())
	if err != nil {
		return View{}, err
	}
	return sessionView(value, inspection, activity), nil
}

func (c *Coordinator) inspectWorkspace(path string) (workspaceapp.DirectoryInspection, error) {
	inspection, err := c.paths.Inspect(path)
	if err != nil {
		return workspaceapp.DirectoryInspection{}, fmt.Errorf("sessions: inspect workspace %q: %w", path, err)
	}
	return inspection, nil
}

func sessionView(value session.Session, inspection workspaceapp.DirectoryInspection, activity Activity) View {
	selection := value.Selection()
	return View{
		ID:              value.ID(),
		Title:           value.Title(),
		Workspace:       workspaceapp.Info{Path: value.Workspace().Path(), DirectoryInspection: inspection},
		Project:         value.Project(),
		Provider:        selection.Provider(),
		Model:           selection.Model(),
		ReasoningEffort: selection.ReasoningEffort(),
		Activity:        activity,
		CreatedAt:       value.CreatedAt(), UpdatedAt: value.UpdatedAt(),
		Favorite: value.Favorite(), Isolated: value.Isolated(), Revision: value.Revision(),
	}
}

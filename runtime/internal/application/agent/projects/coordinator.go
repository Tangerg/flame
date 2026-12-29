package projects

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/samber/lo"
)

type CatalogAnchor struct {
	UpdatedAt time.Time
	ID        identity.ProjectID
}

type CatalogRead struct {
	Archived *bool
	Search   string
	After    *CatalogAnchor
	Limit    int
}

type Store interface {
	Insert(ctx context.Context, value project.Project) error
	Save(ctx context.Context, expectedRevision uint64, value project.Project) error
	Get(ctx context.Context, id identity.ProjectID) (project.Project, error)
	ListPage(ctx context.Context, read CatalogRead) ([]project.Project, error)
	Background(ctx context.Context, id identity.ProjectID, now time.Time, read BackgroundRead) (BackgroundActivity, error)
	SetBackground(ctx context.Context, id identity.ProjectID, policy project.BackgroundPolicy) (project.BackgroundPolicy, error)
}

type Config struct {
	Store         Store
	NewID         func() identity.ProjectID
	Now           func() time.Time
	Invalidations invalidation.Publish
}

type Coordinator struct {
	store         Store
	newID         func() identity.ProjectID
	now           func() time.Time
	invalidations invalidation.Publish
}

func New(config Config) (*Coordinator, error) {
	if lo.IsNil(config.Store) || config.NewID == nil || config.Now == nil || config.Invalidations == nil {
		return nil, errors.New("projects: store, identity source, clock and invalidations are required")
	}
	return &Coordinator{store: config.Store, newID: config.NewID, now: config.Now, invalidations: config.Invalidations}, nil
}

func (c *Coordinator) Create(ctx context.Context, name, instructions string, complete operation.Reply[project.Project]) error {
	value, err := project.New(project.Draft{ID: c.newID(), Name: name, Instructions: instructions, CreatedAt: c.now()})
	if err != nil {
		return err
	}
	if err := complete(ctx, func(ctx context.Context) (project.Project, error) {
		return value, c.store.Insert(ctx, value)
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Projects, ProjectID: value.ID()})
	return nil
}

func (c *Coordinator) Update(ctx context.Context, id identity.ProjectID, expectedRevision uint64, patch project.Patch, complete operation.Reply[project.Project]) error {
	var changed bool
	if err := complete(ctx, func(ctx context.Context) (project.Project, error) {
		current, err := c.store.Get(ctx, id)
		if err != nil {
			return project.Project{}, err
		}
		next, edited, err := current.Edit(expectedRevision, patch, c.now())
		if err != nil || !edited {
			return next, err
		}
		changed = true
		return next, c.store.Save(ctx, expectedRevision, next)
	}); err != nil {
		return err
	}
	if changed {
		c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Projects, ProjectID: id})
	}
	return nil
}

func (c *Coordinator) SetBackground(ctx context.Context, id identity.ProjectID, policy project.BackgroundPolicy, complete operation.Reply[project.BackgroundPolicy]) error {
	if err := complete(ctx, func(ctx context.Context) (project.BackgroundPolicy, error) {
		return c.store.SetBackground(ctx, id, policy)
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Background, ProjectID: id})
	return nil
}

func (c *Coordinator) Get(ctx context.Context, id identity.ProjectID) (project.Project, error) {
	return c.store.Get(ctx, id)
}

const pageNamespace = "projects"

func (c *Coordinator) ListPage(ctx context.Context, archived *bool, search, cursor string, size int) (pagination.Page[project.Project], error) {
	search = strings.ToLower(strings.TrimSpace(search))
	filters := []string{"search", search}
	if archived != nil {
		filters = append(filters, "archived", strconv.FormatBool(*archived))
	}
	key, err := pagination.Decode(cursor, pageNamespace, filters)
	if err != nil {
		return pagination.Page[project.Project]{}, err
	}
	after, err := parseAnchor(key)
	if err != nil {
		return pagination.Page[project.Project]{}, err
	}
	values, err := c.store.ListPage(ctx, CatalogRead{Archived: archived, Search: search, After: after, Limit: size + 1})
	if err != nil {
		return pagination.Page[project.Project]{}, err
	}
	return pagination.PageOf(values, size, pageNamespace, filters, func(value project.Project) []string {
		return []string{strconv.FormatInt(value.UpdatedAt().UnixNano(), 10), value.ID().String()}
	})
}

func parseAnchor(key []string) (*CatalogAnchor, error) {
	if len(key) == 0 {
		return nil, nil
	}
	if len(key) != 2 {
		return nil, pagination.ErrInvalidCursor
	}
	updatedAt, err := strconv.ParseInt(key[0], 10, 64)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	id, err := identity.ParseProject(key[1])
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	return &CatalogAnchor{UpdatedAt: time.Unix(0, updatedAt).UTC(), ID: id}, nil
}

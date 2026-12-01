package scheduling

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/pagination"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/samber/lo"
)

var ErrWorkspaceUnavailable = errors.New("schedules: workspace is unavailable")

type ManagementStore interface {
	ListPage(ctx context.Context, afterCreatedAt time.Time, afterID string, limit int) ([]schedule.Schedule, error)
	Get(ctx context.Context, id string) (schedule.Schedule, error)
	Insert(ctx context.Context, scheduled schedule.Schedule) error
	Update(ctx context.Context, replacement schedule.Replacement) error
	Delete(ctx context.Context, id string, expectedRevision uint64) error
}

type Coordinator struct {
	store         ManagementStore
	paths         CWDResolver
	newScheduleID func() string
	now           func() time.Time
}

type CWDResolver interface {
	ResolveExistingDir(path string) (string, error)
}

type Dependencies struct {
	Store         ManagementStore
	Paths         CWDResolver
	NewScheduleID func() string
}

type UpdateCommand struct {
	ID               string
	Patch            schedule.Patch
	ExpectedRevision uint64
}

func New(deps Dependencies) (*Coordinator, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{name: "store", value: deps.Store},
		{name: "cwd resolver", value: deps.Paths},
		{name: "schedule identity factory", value: deps.NewScheduleID},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("schedules: %s is required", required.name)
		}
	}
	return &Coordinator{
		store:         deps.Store,
		paths:         deps.Paths,
		newScheduleID: deps.NewScheduleID,
		now:           time.Now,
	}, nil
}

const listPageNamespace = "schedules-created-ms"

const listPageLimit = 100

func (c *Coordinator) ListPage(ctx context.Context, cursor string, limit pagination.RequestedLimit) (pagination.Page[schedule.Schedule], error) {
	anchor, err := pagination.Decode(cursor, listPageNamespace, nil)
	if err != nil {
		return pagination.Page[schedule.Schedule]{}, err
	}
	var afterCreatedAt time.Time
	var afterID string
	if len(anchor) > 0 {
		if len(anchor) != 2 {
			return pagination.Page[schedule.Schedule]{}, pagination.ErrInvalidCursor
		}
		afterCreatedAtMillis, parseErr := strconv.ParseInt(anchor[0], 10, 64)
		if parseErr != nil {
			return pagination.Page[schedule.Schedule]{}, pagination.ErrInvalidCursor
		}
		afterCreatedAt = time.UnixMilli(afterCreatedAtMillis).UTC()
		afterID = anchor[1]
		if err := schedule.ValidateID(afterID); err != nil {
			return pagination.Page[schedule.Schedule]{}, pagination.ErrInvalidCursor
		}
	}
	size, err := limit.Resolve(listPageLimit)
	if err != nil {
		return pagination.Page[schedule.Schedule]{}, err
	}
	rows, err := c.store.ListPage(ctx, afterCreatedAt, afterID, size+1)
	if err != nil {
		return pagination.Page[schedule.Schedule]{}, err
	}
	return pagination.PageOf(rows, size, listPageNamespace, nil, func(scheduled schedule.Schedule) []string {
		return []string{strconv.FormatInt(scheduled.CreatedAt().UnixMilli(), 10), scheduled.ID()}
	})
}

func (c *Coordinator) PrepareCreate(ctx context.Context, draft schedule.Draft) (ScheduleMutation, error) {
	created, err := c.admit(draft)
	if err != nil {
		return ScheduleMutation{}, err
	}
	return ScheduleMutation{state: created, persist: func(ctx context.Context) error {
		return c.store.Insert(ctx, created)
	}}, nil
}

func (c *Coordinator) admit(draft schedule.Draft) (schedule.Schedule, error) {
	if err := draft.Validate(); err != nil {
		return schedule.Schedule{}, err
	}
	resolvedCWD, err := c.resolveCWD(draft.CWD)
	if err != nil {
		return schedule.Schedule{}, err
	}
	draft.CWD = resolvedCWD
	return schedule.New(c.newScheduleID(), draft, c.now())
}

func (c *Coordinator) PrepareUpdate(ctx context.Context, cmd UpdateCommand) (ScheduleMutation, error) {
	current, err := c.reviewedSchedule(ctx, cmd.ID, cmd.ExpectedRevision)
	if err != nil {
		return ScheduleMutation{}, err
	}
	patch := cmd.Patch
	if patch.CWD != nil {
		resolved, err := c.resolveCWD(*patch.CWD)
		if err != nil {
			return ScheduleMutation{}, err
		}
		patch.CWD = &resolved
	}
	replacement, err := current.Edit(patch, c.now())
	if err != nil {
		return ScheduleMutation{}, err
	}
	return ScheduleMutation{state: replacement.State(), persist: func(ctx context.Context) error {
		return c.store.Update(ctx, replacement)
	}}, nil
}

func (c *Coordinator) PrepareDelete(ctx context.Context, id string, expectedRevision uint64) (ScheduleMutation, error) {
	current, err := c.reviewedSchedule(ctx, id, expectedRevision)
	if err != nil {
		return ScheduleMutation{}, err
	}
	return ScheduleMutation{state: current, persist: func(ctx context.Context) error {
		return c.store.Delete(ctx, current.ID(), current.Revision())
	}}, nil
}

func (c *Coordinator) reviewedSchedule(ctx context.Context, id string, expectedRevision uint64) (schedule.Schedule, error) {
	if expectedRevision == 0 {
		return schedule.Schedule{}, schedule.ErrRevisionRequired
	}
	current, err := c.store.Get(ctx, id)
	if errors.Is(err, schedule.ErrNotFound) {
		return schedule.Schedule{}, schedule.ErrRevisionConflict
	}
	if err != nil {
		return schedule.Schedule{}, fmt.Errorf("schedules: load reviewed definition %q: %w", id, err)
	}
	if current.Revision() != expectedRevision {
		return schedule.Schedule{}, schedule.ErrRevisionConflict
	}
	return current, nil
}

func (c *Coordinator) resolveCWD(cwd string) (string, error) {
	if cwd == "" {
		return "", nil
	}
	resolved, err := c.paths.ResolveExistingDir(cwd)
	if err != nil {
		return "", fmt.Errorf("%w: resolve %q: %w", ErrWorkspaceUnavailable, cwd, err)
	}
	return resolved, nil
}

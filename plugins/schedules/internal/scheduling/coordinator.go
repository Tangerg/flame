package scheduling

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/samber/lo"
)

var ErrWorkspaceUnavailable = errkind.New("schedules: workspace is unavailable")

type ManagementStore interface {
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
	ResolveWorkspace(context.Context, string) (id, canonical string, err error)
}

type Dependencies struct {
	Store         ManagementStore
	Paths         CWDResolver
	NewScheduleID func() string
}

type UpdateCommand struct {
	ID               string `json:"id" jsonschema_description:"Schedule ID from schedules_list."`
	ExpectedRevision uint64 `json:"expectedRevision" jsonschema:"minimum=1" jsonschema_description:"Revision from schedules_list. Read the schedule again if it has changed."`
	schedule.Patch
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

func (c *Coordinator) PrepareCreate(ctx context.Context, draft schedule.Draft) (ScheduleMutation, error) {
	created, err := c.admit(ctx, draft)
	if err != nil {
		return ScheduleMutation{}, err
	}
	return ScheduleMutation{state: created, persist: func(ctx context.Context) error {
		return c.store.Insert(ctx, created)
	}}, nil
}

func (c *Coordinator) admit(ctx context.Context, draft schedule.Draft) (schedule.Schedule, error) {
	if err := draft.Validate(); err != nil {
		return schedule.Schedule{}, err
	}
	workspaceID, resolvedCWD, err := c.resolveCWD(ctx, draft.CWD)
	if err != nil {
		return schedule.Schedule{}, err
	}
	draft.CWD = resolvedCWD
	return schedule.New(c.newScheduleID(), draft, workspaceID, c.now())
}

func (c *Coordinator) PrepareUpdate(ctx context.Context, cmd UpdateCommand) (ScheduleMutation, error) {
	current, err := c.reviewedSchedule(ctx, cmd.ID, cmd.ExpectedRevision)
	if err != nil {
		return ScheduleMutation{}, err
	}
	patch := cmd.Patch
	var workspaceID string
	if patch.CWD != nil {
		var resolved string
		workspaceID, resolved, err = c.resolveCWD(ctx, *patch.CWD)
		if err != nil {
			return ScheduleMutation{}, err
		}
		patch.CWD = &resolved
	}
	replacement, err := current.Edit(patch, workspaceID, c.now())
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

func (c *Coordinator) resolveCWD(ctx context.Context, cwd string) (string, string, error) {
	if cwd == "" {
		return "", "", nil
	}
	id, resolved, err := c.paths.ResolveWorkspace(ctx, cwd)
	if err != nil {
		return "", "", ErrWorkspaceUnavailable.Wrap(fmt.Errorf("resolve %q: %w", cwd, err))
	}
	return id, resolved, nil
}

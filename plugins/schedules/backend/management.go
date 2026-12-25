package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/google/uuid"
)

// definitions reads and changes what the schedules say. Runtime resolves a
// folder, so that happens before the change opens its transaction.
type definitions struct {
	db      framesqlite.Database
	store   *sqlite.ScheduleStore
	runtime *runtimeclient.Client
}

func (d definitions) list(ctx context.Context, input wire.ListInput) (wire.Page, error) {
	limit, err := pagination.ParseLimit(input.Limit)
	if err != nil {
		return wire.Page{}, pluginsdk.Refuse(err, classify)
	}
	page, err := d.store.Page(ctx, input.ProjectID, input.Cursor, limit)
	return wire.Page{Rows: page.Rows, NextCursor: page.NextCursor}, pluginsdk.Refuse(err, classify)
}

func (d definitions) create(ctx context.Context, command frame.Invocation, draft schedule.Draft) (schedule.Snapshot, error) {
	return pluginstorage.InvokeAfter(ctx, d.db, command, classify, func(ctx context.Context) (schedule.Workspace, error) {
		if err := draft.Validate(); err != nil {
			return schedule.Workspace{}, err
		}
		return d.resolve(ctx, draft.CWD)
	}, func(_ context.Context, workspace schedule.Workspace) (plan pluginstorage.CommandPlan[schedule.Snapshot], err error) {
		created, err := schedule.New(schedule.IDPrefix+uuid.NewString(), draft, workspace, time.Now())
		if err != nil {
			return plan, err
		}
		return pluginstorage.NewCommandPlan(created.Snapshot(), func(ctx context.Context) error {
			return d.store.Insert(ctx, created)
		})
	})
}

func (d definitions) update(ctx context.Context, command frame.Invocation, input wire.UpdateInput) (schedule.Snapshot, error) {
	return pluginstorage.InvokeAfter(ctx, d.db, command, classify, func(ctx context.Context) (*schedule.Workspace, error) {
		// A stale edit is not judged by its fields.
		if _, err := d.reviewed(ctx, input.ID, input.ExpectedRevision); err != nil || input.CWD == nil {
			return nil, err
		}
		workspace, err := d.resolve(ctx, *input.CWD)
		return &workspace, err
	}, func(ctx context.Context, workspace *schedule.Workspace) (plan pluginstorage.CommandPlan[schedule.Snapshot], err error) {
		current, err := d.reviewed(ctx, input.ID, input.ExpectedRevision)
		if err != nil {
			return plan, err
		}
		next, err := current.Edit(input.Patch, workspace, time.Now())
		if err != nil {
			return plan, err
		}
		return pluginstorage.NewCommandPlan(next.Snapshot(), func(ctx context.Context) error {
			if !next.Enabled() {
				if err := d.store.Withdraw(ctx, next.ID()); err != nil {
					return err
				}
			}
			return d.store.Update(ctx, next)
		})
	})
}

func (d definitions) remove(ctx context.Context, input wire.DeleteInput) (plan pluginstorage.CommandPlan[wire.DeleteResult], err error) {
	current, err := d.reviewed(ctx, input.ID, input.ExpectedRevision)
	if err != nil {
		return plan, err
	}
	return pluginstorage.NewCommandPlan(wire.DeleteResult{ID: current.ID(), Revision: current.Revision()}, func(ctx context.Context) error {
		return errors.Join(d.store.Withdraw(ctx, current.ID()), d.store.Delete(ctx, current.ID()))
	})
}

// reviewed reads the definition that the caller has seen. A deleted one has
// changed as well.
func (d definitions) reviewed(ctx context.Context, id string, revision uint64) (schedule.Schedule, error) {
	if revision == 0 {
		return schedule.Schedule{}, schedule.ErrRevisionRequired
	}
	current, err := d.store.Get(ctx, id)
	if errors.Is(err, schedule.ErrNotFound) || err == nil && current.Revision() != revision {
		return schedule.Schedule{}, schedule.ErrRevisionConflict
	}
	return current, err
}

func (d definitions) resolve(ctx context.Context, path string) (schedule.Workspace, error) {
	if path == "" {
		return schedule.Workspace{}, nil
	}
	if d.runtime == nil {
		return schedule.Workspace{}, errors.New("schedules: an isolated package cannot resolve a folder")
	}
	workspace, err := d.runtime.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: path}})
	if err == nil && (workspace.State != protocol.WorkspaceReady || workspace.Root.HostPath == "") {
		err = errors.New("the folder is not available")
	}
	if err != nil {
		return schedule.Workspace{}, errWorkspaceUnavailable.Wrap(fmt.Errorf("resolve %q: %w", path, err))
	}
	return schedule.Workspace{ID: workspace.ID, Path: workspace.Root.HostPath}, nil
}

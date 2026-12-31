package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/google/uuid"
)

func (s *scheduler) list(ctx context.Context, input wire.ListInput) (wire.Page, error) {
	limit, err := pagination.ParseLimit(input.Limit)
	if err != nil {
		return wire.Page{}, pluginsdk.Refuse(err, classify)
	}
	page, err := s.store.Page(ctx, input.ProjectID, input.Cursor, limit)
	return wire.Page{Rows: page.Rows, NextCursor: page.NextCursor}, pluginsdk.Refuse(err, classify)
}

func (s *scheduler) create(ctx context.Context, command frame.Invocation, input wire.CreateInput) (schedule.Snapshot, error) {
	return pluginstorage.InvokeAfter(ctx, s.db, command, classify, func(ctx context.Context) (schedule.Workspace, error) {
		return s.resolve(ctx, input.Locator)
	}, func(_ context.Context, workspace schedule.Workspace) (plan pluginstorage.CommandPlan[schedule.Snapshot], err error) {
		created, err := schedule.New(schedule.IDPrefix+uuid.NewString(), input.Draft, workspace, time.Now())
		if err != nil {
			return plan, err
		}
		return pluginstorage.NewCommandPlan(created.Snapshot(), func(ctx context.Context) error {
			return s.store.Insert(ctx, created)
		})
	})
}

func (s *scheduler) update(ctx context.Context, command frame.Invocation, input wire.UpdateInput) (schedule.Snapshot, error) {
	result, err := pluginstorage.InvokeAfter(ctx, s.db, command, classify, func(ctx context.Context) (*schedule.Workspace, error) {
		if input.Locator == nil {
			return nil, nil
		}
		// Refuse a stale edit before asking Runtime about a replacement folder.
		// A firing can still advance the due time during that lookup.
		if _, err := s.reviewed(ctx, input.ID, input.ExpectedRevision); err != nil {
			return nil, err
		}
		workspace, err := s.resolve(ctx, *input.Locator)
		return &workspace, err
	}, func(ctx context.Context, workspace *schedule.Workspace) (plan pluginstorage.CommandPlan[schedule.Snapshot], err error) {
		current, err := s.reviewed(ctx, input.ID, input.ExpectedRevision)
		if err != nil {
			return plan, err
		}
		next, err := current.Edit(input.Patch, workspace, time.Now())
		if err != nil {
			return plan, err
		}
		return pluginstorage.NewCommandPlan(next.Snapshot(), func(ctx context.Context) error {
			if err := s.store.Update(ctx, next); err != nil {
				return err
			}
			if next.Enabled() {
				return nil
			}
			return s.store.Withdraw(ctx, next.ID(), command.CommandID())
		})
	})
	if err == nil && result.NextRunAt.IsZero() {
		err = s.confirmWithdrawal(ctx, command.CommandID())
	}
	return result, err
}

func (s *scheduler) remove(ctx context.Context, command frame.Invocation, input wire.DeleteInput) (wire.DeleteResult, error) {
	result, err := pluginstorage.Invoke(ctx, s.db, command, classify, func(ctx context.Context) (plan pluginstorage.CommandPlan[wire.DeleteResult], err error) {
		current, err := s.reviewed(ctx, input.ID, input.ExpectedRevision)
		if err != nil {
			return plan, err
		}
		return pluginstorage.NewCommandPlan(wire.DeleteResult{ID: current.ID(), Revision: current.Revision()}, func(ctx context.Context) error {
			if err := s.store.Delete(ctx, current.ID()); err != nil {
				return err
			}
			return s.store.Withdraw(ctx, current.ID(), command.CommandID())
		})
	})
	if err == nil {
		err = s.confirmWithdrawal(ctx, command.CommandID())
	}
	return result, err
}

func (s *scheduler) confirmWithdrawal(ctx context.Context, command string) error {
	firing, found, err := s.store.Withdrawal(ctx, command)
	if err != nil || !found {
		return err
	}
	return s.withdraw(ctx, firing)
}

// reviewed reads the definition that the caller has seen. A deleted one has
// changed as well.
func (s *scheduler) reviewed(ctx context.Context, id string, revision uint64) (schedule.Schedule, error) {
	if revision == 0 {
		return schedule.Schedule{}, schedule.ErrRevisionRequired
	}
	current, withdrawing, err := s.store.Get(ctx, id)
	if errors.Is(err, schedule.ErrNotFound) || err == nil && current.Revision() != revision {
		return schedule.Schedule{}, schedule.ErrRevisionConflict
	}
	if withdrawing {
		return schedule.Schedule{}, errWithdrawalPending
	}
	return current, err
}

func (s *scheduler) resolve(ctx context.Context, locator protocol.Locator) (schedule.Workspace, error) {
	if locator == (protocol.Locator{Kind: protocol.LocatorDefault}) {
		return schedule.Workspace{}, nil
	}
	if s.setup.Runtime == nil {
		return schedule.Workspace{}, errors.New("schedules: an isolated package cannot resolve a folder")
	}
	workspace, err := s.setup.Runtime.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: locator})
	if err == nil && (workspace.State != protocol.WorkspaceReady || workspace.Root.HostPath == "") {
		err = errors.New("the folder is not available")
	}
	if err != nil {
		return schedule.Workspace{}, errWorkspaceUnavailable.Wrap(fmt.Errorf("resolve schedule workspace: %w", err))
	}
	return schedule.Workspace{ID: workspace.ID, Path: workspace.Root.HostPath}, nil
}

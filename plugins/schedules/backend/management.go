package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/schedules/internal/contract"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

func managementCommands(db framesqlite.Database, contracts rpc.Contracts, coordinator *scheduling.Coordinator) ([]frame.Implementation, error) {
	create, createErr := pluginstorage.CommandImplementation(db, contracts.Create, classify, func(ctx context.Context, input schedule.Draft) (pluginstorage.CommandPlan[schedule.Snapshot], error) {
		return definitionPlan(coordinator.PrepareCreate(ctx, input))
	})
	update, updateErr := pluginstorage.CommandImplementation(db, contracts.Update, classify, func(ctx context.Context, input scheduling.UpdateCommand) (pluginstorage.CommandPlan[schedule.Snapshot], error) {
		return definitionPlan(coordinator.PrepareUpdate(ctx, input))
	})
	remove, removeErr := pluginstorage.CommandImplementation(db, contracts.Delete, classify, func(ctx context.Context, input wire.DeleteInput) (pluginstorage.CommandPlan[wire.DeleteResult], error) {
		return prepareScheduleDeletion(ctx, coordinator, input)
	})
	if err := errors.Join(createErr, updateErr, removeErr); err != nil {
		return nil, err
	}
	return []frame.Implementation{create, update, remove}, nil
}

func definitionPlan(mutation scheduling.ScheduleMutation, err error) (pluginstorage.CommandPlan[schedule.Snapshot], error) {
	if err != nil {
		return pluginstorage.CommandPlan[schedule.Snapshot]{}, err
	}
	return pluginstorage.NewCommandPlan(mutation.State().Snapshot(), mutation.Apply)
}

func prepareScheduleDeletion(ctx context.Context, coordinator *scheduling.Coordinator, input wire.DeleteInput) (pluginstorage.CommandPlan[wire.DeleteResult], error) {
	mutation, err := coordinator.PrepareDelete(ctx, input.ID, input.ExpectedRevision)
	if err != nil {
		return pluginstorage.CommandPlan[wire.DeleteResult]{}, err
	}
	deleted := mutation.State()
	return pluginstorage.NewCommandPlan(wire.DeleteResult{ID: deleted.ID(), Revision: deleted.Revision()}, mutation.Apply)
}

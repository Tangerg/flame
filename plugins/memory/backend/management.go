package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/plugins/memory/internal/wire"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

func managementCommands(db framesqlite.Database, contracts rpc.Contracts, review *coordination.Coordinator) ([]frame.Implementation, error) {
	add, addErr := pluginstorage.CommandImplementation(db, contracts.Add, classify, func(ctx context.Context, input wire.AddInput) (pluginstorage.CommandPlan[wire.AddResult], error) {
		mutation, err := review.PrepareAdd(ctx, input.Scope, coordination.Location{CWD: input.CWD, Project: input.Project}, input.Content)
		if err != nil {
			return pluginstorage.CommandPlan[wire.AddResult]{}, err
		}
		return pluginstorage.NewCommandPlan(wire.AddResult{Item: wire.NewItem(mutation.Item), Changed: mutation.Apply != nil}, mutation.Apply)
	})
	update, updateErr := pluginstorage.CommandImplementation(db, contracts.Update, classify, func(ctx context.Context, input wire.UpdateInput) (pluginstorage.CommandPlan[wire.Item], error) {
		current, err := review.Item(ctx, input.ID)
		if err != nil {
			return pluginstorage.CommandPlan[wire.Item]{}, err
		}
		mutation, err := review.PrepareUpdate(ctx, current, input.ExpectedRevision, input.Content, input.Pinned)
		if err != nil {
			return pluginstorage.CommandPlan[wire.Item]{}, err
		}
		return pluginstorage.NewCommandPlan(wire.NewItem(mutation.Item), mutation.Apply)
	})
	remove, removeErr := pluginstorage.CommandImplementation(db, contracts.Delete, classify, func(ctx context.Context, input wire.ItemInput) (pluginstorage.CommandPlan[wire.Ack], error) {
		current, err := review.Item(ctx, input.ID)
		if err != nil {
			return pluginstorage.CommandPlan[wire.Ack]{}, err
		}
		mutation, err := review.PrepareDelete(current, input.ExpectedRevision)
		if err != nil {
			return pluginstorage.CommandPlan[wire.Ack]{}, err
		}
		return pluginstorage.NewCommandPlan(wire.Ack{}, mutation.Apply)
	})
	decide, decideErr := pluginstorage.CommandImplementation(db, contracts.Review, classify, func(ctx context.Context, input wire.ReviewInput) (pluginstorage.CommandPlan[wire.Ack], error) {
		current, err := review.Item(ctx, input.ID)
		if err != nil {
			return pluginstorage.CommandPlan[wire.Ack]{}, err
		}
		mutation, err := review.PrepareReview(current, input.ExpectedRevision, input.Decision)
		if err != nil {
			return pluginstorage.CommandPlan[wire.Ack]{}, err
		}
		return pluginstorage.NewCommandPlan(wire.Ack{}, mutation.Apply)
	})
	return []frame.Implementation{add, update, remove, decide}, errors.Join(addErr, updateErr, removeErr, decideErr)
}

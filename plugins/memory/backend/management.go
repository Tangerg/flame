package main

import (
	"context"
	"errors"
	frame "github.com/Tangerg/frame/sdk/go"

	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

func managementCommands(db framesqlite.Database, contracts rpc.Contracts, review *coordination.Coordinator) ([]frame.Implementation, error) {
	add, addErr := pluginstorage.CommandImplementation(db, contracts.Add, classify, func(ctx context.Context, input rpc.AddInput) (pluginstorage.CommandPlan[rpc.AddResult], error) {
		mutation, err := review.PrepareAdd(ctx, input.Scope, coordination.Location{CWD: input.CWD, Project: input.Project}, input.Content)
		if err != nil {
			return pluginstorage.CommandPlan[rpc.AddResult]{}, err
		}
		return pluginstorage.NewCommandPlan(rpc.AddResult{Item: rpc.NewItem(mutation.Item()), Changed: mutation.Changed()}, mutation.Apply)
	})
	update, updateErr := pluginstorage.CommandImplementation(db, contracts.Update, classify, func(ctx context.Context, input rpc.UpdateInput) (pluginstorage.CommandPlan[rpc.Item], error) {
		mutation, err := review.PrepareUpdate(ctx, input.ID, input.ExpectedRevision, input.Content, input.Pinned)
		if err != nil {
			return pluginstorage.CommandPlan[rpc.Item]{}, err
		}
		return pluginstorage.NewCommandPlan(rpc.NewItem(mutation.Item()), mutation.Apply)
	})
	remove, removeErr := pluginstorage.CommandImplementation(db, contracts.Delete, classify, func(ctx context.Context, input rpc.ItemInput) (pluginstorage.CommandPlan[rpc.Ack], error) {
		mutation, err := review.PrepareDelete(ctx, input.ID, input.ExpectedRevision)
		if err != nil {
			return pluginstorage.CommandPlan[rpc.Ack]{}, err
		}
		return pluginstorage.NewCommandPlan(rpc.Ack{}, mutation.Apply)
	})
	decide, decideErr := pluginstorage.CommandImplementation(db, contracts.Review, classify, func(ctx context.Context, input rpc.ReviewInput) (pluginstorage.CommandPlan[rpc.Ack], error) {
		mutation, err := review.PrepareReview(ctx, input.ID, input.ExpectedRevision, input.Decision)
		if err != nil {
			return pluginstorage.CommandPlan[rpc.Ack]{}, err
		}
		return pluginstorage.NewCommandPlan(rpc.Ack{}, mutation.Apply)
	})
	return []frame.Implementation{add, update, remove, decide}, errors.Join(addErr, updateErr, removeErr, decideErr)
}

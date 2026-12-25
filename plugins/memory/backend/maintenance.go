package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
)

func (m memoryServer) maintain(ctx context.Context, invocation frame.Invocation, input rpc.MaintenanceInput) (rpc.MaintenanceResult, error) {
	return pluginstorage.Perform(ctx, m.db, invocation, classify, pluginstorage.External[rpc.MaintenanceResult]{
		Accept: func(context.Context) error {
			if input.Compacted && !m.host.Valid() {
				return errors.New("memory: the Runtime host is required")
			}
			return nil
		},
		Run: func(ctx context.Context) (pluginstorage.CommandPlan[rpc.MaintenanceResult], error) {
			var result rpc.MaintenanceResult
			if input.Compacted {
				var err error
				if result, err = m.consolidate(ctx, input); err != nil {
					return pluginstorage.CommandPlan[rpc.MaintenanceResult]{}, err
				}
			}
			return pluginstorage.NewCommandPlan(result, nil)
		},
	})
}

func (m memoryServer) consolidate(ctx context.Context, input rpc.MaintenanceInput) (rpc.MaintenanceResult, error) {
	sessionID, err := identity.ParseOptionalSession(input.SessionID)
	if err != nil {
		return rpc.MaintenanceResult{}, coordination.ErrInvalidInput.Wrap(err)
	}
	consolidator, err := coordination.NewMemoryConsolidator(m.store, remoteModels{host: m.host})
	if err != nil {
		return rpc.MaintenanceResult{}, err
	}
	publication, err := consolidator.Prepare(ctx, sessionID, input.Project, coordination.Conversation(input.Conversation))
	if err != nil {
		// Even a lost model reply has published nothing.
		return rpc.MaintenanceResult{}, pluginsdk.Failed(pluginsdk.Refuse(err, classify))
	}
	if publication == nil {
		return rpc.MaintenanceResult{}, nil
	}
	published, err := m.store.Reconcile(ctx, *publication)
	if published {
		coordination.RecordPublishedGeneration(ctx)
	}
	return rpc.MaintenanceResult{Published: published}, err
}

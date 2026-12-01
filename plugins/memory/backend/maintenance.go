package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"

	sdk "github.com/Tangerg/go-sdk/mcp"
)

func (m memoryServer) maintain(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[rpc.MaintenanceInput]) (rpc.MaintenanceResult, error) {
	input := command.Input
	admitted, err := command.RequestInput()
	if err != nil {
		return rpc.MaintenanceResult{}, err
	}
	var grant pluginmcp.CallbackRef
	prepared, original, err := pluginstorage.AdmitCommand(ctx, m.db, rpc.Maintain, string(command.ID), admitted, func(ctx context.Context) error {
		if !input.Compacted {
			return nil
		}
		var err error
		grant, err = pluginmcp.CallbackFromContext(ctx)
		return err
	})
	if err != nil {
		return rpc.MaintenanceResult{}, err
	}
	if prepared == nil {
		return pluginmcp.DecodeReply[rpc.MaintenanceResult](original)
	}
	if !prepared.NewlyAdmitted() {
		return rpc.MaintenanceResult{}, pluginstorage.ErrCommandUnconfirmed
	}
	publication, err := m.prepareMaintenance(ctx, input, grant)
	if err != nil {
		return pluginstorage.CompleteExternalCommand(ctx, prepared, classify, func(context.Context) (pluginstorage.CommandPlan[rpc.MaintenanceResult], error) {
			return pluginstorage.CommandPlan[rpc.MaintenanceResult]{}, err
		})
	}
	return m.commitMaintenance(ctx, prepared, publication)
}

func (m memoryServer) prepareMaintenance(ctx context.Context, input rpc.MaintenanceInput, grant pluginmcp.CallbackRef) (*agentmemory.Publication, error) {
	if !input.Compacted {
		return nil, nil
	}
	sessionID, err := identity.ParseOptionalSession(input.SessionID)
	if err != nil {
		return nil, errors.Join(coordination.ErrInvalidInput, err)
	}
	consolidator, err := coordination.NewMemoryConsolidator(m.store, remoteModels{grant: grant})
	if err != nil {
		return nil, err
	}
	return consolidator.Prepare(ctx, sessionID, input.Project, coordination.Conversation(input.Conversation))
}

func (m memoryServer) commitMaintenance(ctx context.Context, command *pluginstorage.PreparedCommand, publication *agentmemory.Publication) (rpc.MaintenanceResult, error) {
	var result rpc.MaintenanceResult
	err := m.db.RunInTx(ctx, func(ctx context.Context) error {
		if publication != nil {
			published, err := m.store.Reconcile(ctx, *publication)
			if err != nil {
				return err
			}
			result.Published = published
		}
		reply, err := pluginmcp.EncodeReply(result, nil, nil)
		if err != nil {
			return err
		}
		return command.Complete(ctx, reply.Bytes())
	})
	if err != nil {
		return rpc.MaintenanceResult{}, errors.Join(pluginmcp.ErrOutcomeUnconfirmed, err)
	}
	if result.Published {
		coordination.RecordPublishedGeneration(ctx)
	}
	return result, nil
}

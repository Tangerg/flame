package main

import (
	"context"
	"errors"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
)

func (m memoryServer) maintain(ctx context.Context, invocation frame.Invocation, input rpc.MaintenanceInput) (rpc.MaintenanceResult, error) {
	prepared, original, err := pluginstorage.AdmitCommand(ctx, m.db, rpc.Maintain, invocation.CommandID(), invocation.Input(), func(context.Context) error {
		if input.Compacted && m.host == nil {
			return errors.New("memory: the Runtime host is required")
		}
		return nil
	})
	if err != nil {
		return rpc.MaintenanceResult{}, err
	}
	if prepared == nil {
		return pluginsdk.DecodeReply[rpc.MaintenanceResult](original)
	}
	if !prepared.NewlyAdmitted() {
		return rpc.MaintenanceResult{}, pluginstorage.ErrCommandUnconfirmed
	}
	publication, err := m.prepareMaintenance(ctx, input)
	if err != nil {
		return pluginstorage.CompleteExternalCommand(ctx, prepared, classify, func(context.Context) (pluginstorage.CommandPlan[rpc.MaintenanceResult], error) {
			return pluginstorage.CommandPlan[rpc.MaintenanceResult]{}, err
		})
	}
	return m.commitMaintenance(ctx, prepared, publication)
}

func (m memoryServer) prepareMaintenance(ctx context.Context, input rpc.MaintenanceInput) (*agentmemory.Publication, error) {
	if !input.Compacted {
		return nil, nil
	}
	sessionID, err := identity.ParseOptionalSession(input.SessionID)
	if err != nil {
		return nil, errors.Join(coordination.ErrInvalidInput, err)
	}
	consolidator, err := coordination.NewMemoryConsolidator(m.store, remoteModels{host: m.host})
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
		reply, err := pluginsdk.EncodeReply(result, nil, nil)
		if err != nil {
			return err
		}
		return command.Complete(ctx, reply.Bytes())
	})
	if err != nil {
		return rpc.MaintenanceResult{}, errors.Join(frame.ErrOutcomeUnknown, err)
	}
	if result.Published {
		coordination.RecordPublishedGeneration(ctx)
	}
	return result, nil
}

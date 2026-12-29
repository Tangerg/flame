package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/plugins/memory/internal/sqlite"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

// learner keeps the durable facts of a conversation whose earlier messages a
// compaction has replaced.
type learner struct {
	db         framesqlite.Database
	store      *sqlite.AgentMemoryStore
	setup      backend.Setup
	operations protocol.Source
}

func (l learner) complete(ctx context.Context, invocation frame.Invocation, completed runmaintenance.CompletedRun) (struct{}, error) {
	return pluginstorage.Perform(ctx, l.db, invocation, classify, pluginstorage.External[struct{}]{
		Run: func(ctx context.Context) (pluginstorage.CommandPlan[struct{}], error) {
			if completed.Compacted {
				if err := l.learn(ctx, completed.SessionID); err != nil {
					// What it wrote is committed, and even a lost model reply left nothing in doubt.
					return pluginstorage.CommandPlan[struct{}]{}, pluginsdk.Failed(pluginsdk.Refuse(err, classify))
				}
			}
			return pluginstorage.NewCommandPlan(struct{}{}, nil)
		},
	})
}

func (l learner) learn(ctx context.Context, sessionID string) error {
	id, err := identity.ParseSession(sessionID)
	if err != nil {
		return coordination.ErrInvalidInput.Wrap(err)
	}
	location, found, err := l.locate(ctx, sessionID)
	if err != nil || !found {
		return err
	}
	project, err := location.ProjectTarget()
	if err != nil {
		return err
	}
	conversation, err := pluginsdk.ReadConversation(ctx, l.setup.Host, sessionID)
	if err != nil || conversation.Transcript == "" {
		return err
	}
	consolidator, err := coordination.NewMemoryConsolidator(l.store, pluginsdk.HostModel{Host: l.setup.Host})
	if err != nil {
		return err
	}
	publication, err := consolidator.Prepare(ctx, id, project, conversation.Transcript)
	if err != nil || publication == nil {
		return err
	}
	published, err := l.store.Reconcile(ctx, *publication)
	if err != nil || !published {
		return err
	}
	if err := l.setup.Announce(ctx, l.operations); err != nil {
		slog.WarnContext(ctx, "memory: announce new proposals", "error", err)
	}
	return nil
}

// locate finds where a Session works, unless it has been deleted meanwhile.
func (l learner) locate(ctx context.Context, sessionID string) (coordination.Location, bool, error) {
	session, err := l.setup.Runtime.GetSession(ctx, protocol.GetSessionRequest{SessionID: sessionID})
	if errors.Is(err, protocol.ErrNotFound) {
		return coordination.Location{}, false, nil
	}
	if err != nil {
		return coordination.Location{}, false, err
	}
	if session.ProjectID != "" {
		return coordination.Location{Project: session.ProjectID}, true, nil
	}
	workspaces, err := l.setup.Runtime.ListWorkspaces(ctx, protocol.ListWorkspacesRequest{WorkspaceID: session.WorkspaceID})
	if err != nil || len(workspaces.Data) == 0 {
		return coordination.Location{}, false, err
	}
	return coordination.Location{CWD: workspaces.Data[0].Root.HostPath}, true, nil
}

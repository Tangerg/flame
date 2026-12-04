package main

import (
	"context"
	"errors"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
)

type dispatchCommit struct {
	store   scheduling.DispatchStore
	db      framesqlite.Database
	command *pluginstorage.PreparedCommand
}

func (s dispatchCommit) AcceptRun(ctx context.Context, request schedule.RunRequest) error {
	err := s.db.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.AcceptRun(ctx, request); err != nil {
			return err
		}
		result, err := pluginmcp.EncodeReply(scheduling.NewRunReference(request), nil, nil)
		if err != nil {
			return err
		}
		return s.command.Complete(ctx, result.Bytes())
	})
	if err != nil {
		return errors.Join(pluginmcp.ErrOutcomeUnconfirmed, err)
	}
	return nil
}

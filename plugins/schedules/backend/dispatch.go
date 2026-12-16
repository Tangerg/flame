package main

import (
	"context"
	"errors"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
)

type dispatchCommit struct {
	store   scheduling.DispatchStore
	db      framesqlite.Database
	command *pluginstorage.Admission[schedule.RunReference]
}

func (s dispatchCommit) AcceptRun(ctx context.Context, request schedule.RunRequest) error {
	err := s.db.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.AcceptRun(ctx, request); err != nil {
			return err
		}
		result, err := pluginsdk.EncodeReply(schedule.NewRunReference(request), nil, nil)
		if err != nil {
			return err
		}
		return s.command.Complete(ctx, result)
	})
	if err != nil {
		return errors.Join(frame.ErrOutcomeUnknown, err)
	}
	return nil
}

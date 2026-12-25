package main

import (
	"context"
	"time"

	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

const idleRetention = 30 * 24 * time.Hour

// archivist retires the learned skills that nobody has used for a while.
type archivist struct {
	db      framesqlite.Database
	library skillprovider.Library
}

func (a archivist) complete(ctx context.Context, invocation frame.Invocation, completed runmaintenance.CompletedRun) (struct{}, error) {
	return pluginstorage.Perform(ctx, a.db, invocation, nil, pluginstorage.External[struct{}]{
		Run: func(ctx context.Context) (pluginstorage.CommandPlan[struct{}], error) {
			err := a.library.ArchiveIdle(ctx, completed.FinishedAt.Add(-idleRetention))
			if refusal, refused := frame.RefusalOf(err); refused && refusal.Code == skillprovider.NotChosen {
				err = nil
			}
			if err != nil {
				return pluginstorage.CommandPlan[struct{}]{}, err
			}
			return pluginstorage.NewCommandPlan(struct{}{}, nil)
		},
	})
}

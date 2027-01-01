package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/session-search/internal/contract"
	"github.com/Tangerg/flame/plugins/session-search/internal/history"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const contribution = "session-search"

const toolSummary = "Find and read what was said in earlier sessions."

func newUnit(data string) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			index, err := history.Open(ctx, data)
			if err != nil {
				return backend.Prepared{}, err
			}
			if err := setup.Cleanup("index", index.Close); err != nil {
				return backend.Prepared{}, err
			}
			follower := newFollower(index, setup)
			reader := reader{index: index, runtime: setup.Runtime, behind: follower.behind}
			find, findErr := contracts.Find.ImplementQuery(reader.find)
			tools, toolsErr := reader.tools()
			if err := errors.Join(findErr, toolsErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: {find}},
				ToolSummary:   toolSummary,
				Tools:         tools,
				Activate:      follower.start,
			}, nil
		},
	}, nil
}

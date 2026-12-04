package main

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	wire "github.com/Tangerg/flame/packages/go-sdk/mcpconnector"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/backend"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	connectormcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcpconnector/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"

	"github.com/Tangerg/frame/sdk/go/sqlite"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func run(ctx context.Context, data string) (returned error) {
	db, err := sqlite.OpenSchema(ctx, filepath.Join(data, "external-servers.db"), []string{entriesSchema, attemptsSchema, pluginstorage.CommandsSchema})
	if err != nil {
		return errors.Join(err, db.Close())
	}
	defer func() { returned = errors.Join(returned, db.Close()) }()
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.mcp", Version: "2.0.0"}, nil)
	bound, err := pluginmcp.NewBackend(server)
	if err != nil {
		return err
	}
	defer func() { returned = errors.Join(returned, bound.Close()) }()
	if err := register(bound, db); err != nil {
		return err
	}
	return server.Run(ctx, &sdk.StdioTransport{})
}

func register(bound *pluginmcp.Backend, db sqlite.Database) error {
	m, err := connectormcp.NewMethods()
	if err != nil {
		return err
	}
	c := catalog{db: db, now: time.Now}
	if err := m.List.RegisterServer(bound, nil, func(ctx context.Context, _ *sdk.ServerSession, cmd pluginmcp.Command[wire.Selector]) (wire.Directory, error) {
		return c.list(ctx, cmd.Input)
	}); err != nil {
		return err
	}
	if err := pluginstorage.RegisterCommand(bound, db, m.Recover, nil, c.prepareRecovery); err != nil {
		return err
	}
	if err := pluginstorage.RegisterCommand(bound, db, m.Change, nil, c.prepareChange); err != nil {
		return err
	}
	if err := pluginstorage.RegisterCommand(bound, db, m.Start, nil, c.prepareStart); err != nil {
		return err
	}
	if err := m.RetireStart.RegisterServer(bound, nil, func(ctx context.Context, _ *sdk.ServerSession, cmd pluginmcp.Command[wire.Start]) (wire.StartDecision, error) {
		input, err := cmd.RequestInput()
		if err != nil {
			return "", err
		}
		// Retirement uses the same receipt as admission, which fences late deliveries.
		return pluginstorage.Command(ctx, db, m.Start.Name(), string(cmd.ID), input, nil, func(context.Context, wire.Start) (pluginstorage.CommandPlan[wire.StartDecision], error) {
			return pluginstorage.NewCommandPlan(wire.StartRetired, nil)
		})
	}); err != nil {
		return err
	}
	if err := pluginstorage.RegisterCommand(bound, db, m.Finish, nil, c.prepareFinish); err != nil {
		return err
	}
	if err := m.Get.RegisterServer(bound, nil, func(ctx context.Context, _ *sdk.ServerSession, cmd pluginmcp.Command[wire.Request]) (wire.AttemptResult, error) {
		return c.get(ctx, cmd.Input)
	}); err != nil {
		return err
	}
	if err := pluginstorage.RegisterReceipts(bound, db); err != nil {
		return err
	}
	if err := bound.BindCapability(wire.Export, m.Contract); err != nil {
		return err
	}
	return bound.Publish()
}

func main() { backend.Main("external MCP connector", run) }

package main

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	wire "github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	connectormcp "github.com/Tangerg/flame/sdk/go/plugin/mcpconnector"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

func run(ctx context.Context, data string) (returned error) {
	db, err := sqlite.OpenSchema(ctx, filepath.Join(data, "external-servers.db"), []string{entriesSchema, attemptsSchema, pluginstorage.CommandsSchema})
	if err != nil {
		return err
	}
	defer func() { returned = errors.Join(returned, db.Close()) }()
	unit, err := newUnit(db)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func newUnit(db sqlite.Database) (backend.Unit, error) {
	m, err := connectormcp.NewMethods()
	if err != nil {
		return backend.Unit{}, err
	}
	c := catalog{db: db, now: time.Now}
	list, listErr := m.List.ImplementQuery(c.list)
	recovery, recoveryErr := pluginstorage.CommandImplementation(db, m.Recover, nil, c.prepareRecovery)
	change, changeErr := pluginstorage.CommandImplementation(db, m.Change, nil, c.prepareChange)
	start, startErr := pluginstorage.CommandImplementation(db, m.Start, nil, c.prepareStart)
	finish, finishErr := pluginstorage.CommandImplementation(db, m.Finish, nil, c.prepareFinish)
	get, getErr := m.Get.ImplementQuery(c.get)
	if err := errors.Join(listErr, recoveryErr, changeErr, startErr, finishErr, getErr); err != nil {
		return backend.Unit{}, err
	}
	startMethod := m.Start.Method().Name()
	// Retirement uses the same receipt as admission, which fences late deliveries.
	retire, err := m.RetireStart.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ wire.Start) (wire.StartDecision, error) {
		return pluginstorage.Command(ctx, db, startMethod, invocation.CommandID(), invocation.Input(), nil, func(context.Context, wire.Start) (pluginstorage.CommandPlan[wire.StartDecision], error) {
			return pluginstorage.NewCommandPlan(wire.StartRetired, nil)
		})
	})
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "connector",
		Contributions: map[string]*plugincontract.Capability{wire.Export: m.Contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{wire.Export: {list, recovery, change, start, retire, finish, get}},
				Receipts:      pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}

func main() { backend.Main("external MCP connector", run) }

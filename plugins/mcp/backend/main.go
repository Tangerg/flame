package main

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	connectormcp "github.com/Tangerg/flame/sdk/go/plugin/mcpconnector"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

func newUnit(data string) (backend.Unit, error) {
	m, err := connectormcp.NewMethods()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{mcpconnector.Export: m.Contract},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, "external-servers.db"), entriesSchema, attemptsSchema)
			if err != nil {
				return backend.Prepared{}, err
			}
			c := catalog{db: db, now: time.Now}
			list, listErr := m.List.ImplementQuery(c.list)
			recovery, recoveryErr := pluginstorage.CommandImplementation(db, m.Recover, nil, c.prepareRecovery)
			change, changeErr := pluginstorage.CommandImplementation(db, m.Change, nil, c.prepareChange)
			start, startErr := pluginstorage.CommandImplementation(db, m.Start, nil, c.prepareStart)
			finish, finishErr := pluginstorage.CommandImplementation(db, m.Finish, nil, c.prepareFinish)
			get, getErr := m.Get.ImplementQuery(c.get)
			if err := errors.Join(listErr, recoveryErr, changeErr, startErr, finishErr, getErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{mcpconnector.Export: {list, recovery, change, start, finish, get}},
				Receipts:      pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}

func main() { backend.Main(newUnit) }

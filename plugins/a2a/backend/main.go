package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

const maxAgentsConfigBytes = 1 << 20

func run(ctx context.Context, database string) (err error) {
	var specs []agentSpec
	if raw, configured := os.LookupEnv("A2A_AGENTS"); configured {
		if len(raw) > maxAgentsConfigBytes {
			return errors.New("a2a: A2A_AGENTS exceeds the configuration limit")
		}
		if err := json.Unmarshal([]byte(raw), &specs, json.RejectUnknownMembers(true)); err != nil || specs == nil {
			return errors.New("a2a: A2A_AGENTS must be a valid agent configuration array")
		}
	}
	connector, err := openConnector(ctx, database, specs)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, connector.db.Close()) }()
	unit, err := newUnit(connector)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.MainWithReceipts("a2a", run) }

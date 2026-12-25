package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type pluginCommandStore struct{ db *database }

type storedPluginCommand struct {
	Method         string                  `json:"method"`
	Input          framevalue.JSON         `json:"input"`
	Installation   identity.InstallationID `json:"installation"`
	Release        framevalue.Digest       `json:"release"`
	Contribution   plugin.ContributionID   `json:"contribution"`
	Contract       string                  `json:"contract"`
	ContractDigest framevalue.Digest       `json:"contractDigest"`
	Server         mcpserver.ServerName    `json:"server"`
	Invocation     framecall.Invocation    `json:"invocation"`
}

func (s storedPluginCommand) restore(id string, phase plugin.CommandPhase) (*plugin.Command, error) {
	return plugin.RestoreCommand(plugin.CommandRecord{
		ID: id, Method: s.Method, Input: s.Input,
		Source: plugin.ContributionSource{
			Installation: s.Installation, Release: s.Release, Contribution: s.Contribution,
			Contract: s.Contract, ContractDigest: s.ContractDigest,
		},
		Server: s.Server, Invocation: s.Invocation, Phase: phase,
	})
}

func (s *pluginCommandStore) Get(ctx context.Context, id string) (*plugin.Command, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (*plugin.Command, bool, error) {
		return s.db.readPluginCommand(ctx, id)
	})
}

func (db *database) readPluginCommand(ctx context.Context, id string) (*plugin.Command, bool, error) {
	var phase plugin.CommandPhase
	var record []byte
	err := db.connection(ctx).QueryRowContext(ctx, `SELECT phase,record FROM plugin_commands WHERE id=?`, id).Scan(&phase, &record)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if phase == plugin.CommandRetired {
		command, err := plugin.NewRetirement(id)
		return command, err == nil, err
	}
	var stored storedPluginCommand
	if err := decodeStoredJSON(record, &stored); err != nil {
		return nil, false, err
	}
	command, err := stored.restore(id, phase)
	return command, err == nil, err
}

func (s *pluginCommandStore) Add(ctx context.Context, command *plugin.Command) error {
	record := command.Snapshot()
	now := time.Now().UnixMilli()
	var stored, retiredAt any
	if command.Retired() {
		retiredAt = now
	} else {
		encoded, err := encodeStoredJSON(storedPluginCommand{
			Method: record.Method, Input: record.Input,
			Installation: record.Source.Installation, Release: record.Source.Release, Contribution: record.Source.Contribution,
			Contract: record.Source.Contract, ContractDigest: record.Source.ContractDigest,
			Server: record.Server, Invocation: record.Invocation,
		})
		if err != nil {
			return err
		}
		stored = string(encoded)
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		db := s.db.connection(ctx)
		if _, err := db.ExecContext(ctx, `INSERT INTO plugin_commands(id,phase,record,retired_at) VALUES(?,?,?,?)`, record.ID, record.Phase, stored, retiredAt); err != nil {
			return err
		}
		// Only a public command reserves its caller's key. An internal one may
		// take part in the transaction of another command.
		origin := operation.OriginatingCommand(ctx)
		if origin.PluginID != record.ID || origin.PluginKey == "" {
			return nil
		}
		result, err := db.ExecContext(ctx, `INSERT INTO idempotency_records(key,kind,method,request_id,decided_at,plugin_id,fingerprint)
			VALUES(?,?,?,?,?,?,?) ON CONFLICT(key) DO NOTHING`, origin.PluginKey, idempotencyPlugin, origin.Method, origin.RequestID, now, record.ID, origin.Fingerprint)
		if err != nil {
			return err
		}
		if reserved, err := result.RowsAffected(); err != nil || reserved == 1 {
			return err
		}
		return plugin.ErrCommandConflict
	})
}

func (s *pluginCommandStore) Save(ctx context.Context, command *plugin.Command) error {
	record := command.Snapshot()
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `UPDATE plugin_commands SET phase=? WHERE id=?`, record.Phase, record.ID)
		return err
	})
}

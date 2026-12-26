package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

// commandRecord is empty when only the identity of a command is retained.
var commandRecord = sqljson.New[plugin.CommandRecord]("record").OrNull()

type pluginCommandStore struct{ db *database }

func (s *pluginCommandStore) Get(ctx context.Context, id string) (*plugin.Command, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (*plugin.Command, bool, error) {
		return s.db.readPluginCommand(ctx, id)
	})
}

func (db *database) readPluginCommand(ctx context.Context, id string) (*plugin.Command, bool, error) {
	var record *plugin.CommandRecord
	var phase plugin.CommandPhase
	err := db.connection(ctx).QueryRowContext(ctx, `SELECT record,phase FROM plugin_commands WHERE id=?`, id).Scan(commandRecord.Into(&record), &phase)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if record == nil {
		command, err := plugin.NewRetirement(id)
		return command, err == nil, err
	}
	record.Phase = phase
	command, err := plugin.RestoreCommand(*record)
	return command, err == nil, err
}

func (s *pluginCommandStore) Add(ctx context.Context, command *plugin.Command) error {
	record := command.Snapshot()
	now := time.Now().UnixMilli()
	stored, retiredAt := &record, sql.NullInt64{}
	if command.Retired() {
		stored, retiredAt = nil, sql.NullInt64{Int64: now, Valid: true}
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		db := s.db.connection(ctx)
		if _, err := db.ExecContext(ctx, `INSERT INTO plugin_commands(id,phase,record,retired_at) VALUES(?,?,?,?)`, record.ID(), record.Phase, commandRecord.Of(stored), retiredAt); err != nil {
			return err
		}
		// Only a public command reserves its caller's key. An internal one may
		// take part in the transaction of another command.
		origin := operation.OriginatingCommand(ctx)
		if origin.PluginID != record.ID() || origin.PluginKey == "" {
			return nil
		}
		result, err := db.ExecContext(ctx, `INSERT INTO idempotency_records(key,kind,method,request_id,decided_at,plugin_id,fingerprint)
			VALUES(?,?,?,?,?,?,?) ON CONFLICT(key) DO NOTHING`, origin.PluginKey, idempotencyPlugin, origin.Method, origin.RequestID, now, record.ID(), origin.Fingerprint)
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
		_, err := s.db.connection(ctx).ExecContext(ctx, `UPDATE plugin_commands SET phase=? WHERE id=?`, record.Phase, record.ID())
		return err
	})
}

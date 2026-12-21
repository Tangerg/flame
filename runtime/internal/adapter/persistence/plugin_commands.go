package persistence

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	flameidentity "github.com/Tangerg/flame/sdk/go/identity"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type pluginCommandStore struct {
	db     *database
	commit func(context.Context, []byte, func(context.Context) error) error
}

func newPluginCommandStore(db *database, commit func(context.Context, []byte, func(context.Context) error) error) *pluginCommandStore {
	return &pluginCommandStore{db: db, commit: commit}
}

type storedPluginCommandBinding struct {
	Method         string               `json:"method"`
	Input          string               `json:"input"`
	Contract       string               `json:"contract"`
	InstallationID string               `json:"installationId"`
	Digest         string               `json:"digest"`
	Server         string               `json:"server"`
	Contribution   string               `json:"contribution"`
	Invocation     framecall.Invocation `json:"invocation"`
}

func (b storedPluginCommandBinding) provider() (plugin.Dependency, error) {
	installation, err := flameidentity.ParseInstallation(b.InstallationID)
	if err != nil {
		return plugin.Dependency{}, err
	}
	digest, err := framevalue.ParseDigest(b.Digest)
	if err != nil {
		return plugin.Dependency{}, err
	}
	return plugin.Dependency{InstallationID: installation, Digest: digest}, nil
}

func (b storedPluginCommandBinding) restore(id string, phase plugin.CommandPhase, activation plugin.Activation) (*plugin.Command, error) {
	record := plugin.CommandBinding{ID: id, Phase: phase, Method: b.Method, Invocation: b.Invocation}
	record.Activation = activation
	var err error
	if record.Input, err = framevalue.ParseJSON([]byte(b.Input)); err != nil {
		return nil, err
	}
	if record.Contract, err = framevalue.ParseJSON([]byte(b.Contract)); err != nil {
		return nil, err
	}
	if record.Provider, err = b.provider(); err != nil {
		return nil, err
	}
	if record.Server, err = mcpserver.ParseServerName(b.Server); err != nil {
		return nil, err
	}
	if record.Contribution, err = plugin.ParseContributionID(b.Contribution); err != nil {
		return nil, err
	}
	return plugin.RestoreCommand(record)
}

func (s *pluginCommandStore) Get(ctx context.Context, id string) (*plugin.Command, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (*plugin.Command, bool, error) {
		return s.db.readPluginCommand(ctx, id)
	})
}

func (db *database) readPluginCommand(ctx context.Context, id string) (*plugin.Command, bool, error) {
	var phase plugin.CommandPhase
	var binding, digest, canonical sql.NullString
	err := db.connection(ctx).QueryRowContext(ctx, `SELECT command.phase,command.binding_json,command.binding_digest,record.canonical
			FROM plugin_commands command LEFT JOIN plugin_binding_records record ON record.digest=command.binding_digest
			WHERE command.id=?`, id).Scan(&phase, &binding, &digest, &canonical)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !binding.Valid {
		if phase != plugin.CommandRetired {
			return nil, false, plugin.ErrInvalid
		}
		command, err := plugin.NewUnboundRetirement(id)
		return command, err == nil, err
	}
	var record storedPluginCommandBinding
	if err := json.Unmarshal([]byte(binding.String), &record, json.RejectUnknownMembers(true)); err != nil {
		return nil, false, err
	}
	activation, err := readPluginActivation(digest.String, canonical.String)
	if err != nil {
		return nil, false, err
	}
	command, err := record.restore(id, phase, activation)
	return command, err == nil, err
}

func (s *pluginCommandStore) Save(ctx context.Context, command *plugin.Command, receipt operation.Reply[struct{}]) error {
	if command == nil {
		return plugin.ErrInvalid
	}
	record := command.Snapshot()
	var binding sql.NullString
	var bindingDigest string
	if command.HasBinding() {
		encoded, err := json.Marshal(storedPluginCommandBinding{
			Method:         record.Method,
			Input:          record.Input.String(),
			Contract:       record.Contract.String(),
			InstallationID: record.Provider.InstallationID.String(),
			Digest:         record.Provider.Digest.String(),
			Server:         record.Server.String(),
			Contribution:   record.Contribution.String(),
			Invocation:     record.Invocation,
		})
		if err != nil {
			return err
		}
		binding = sql.NullString{String: string(encoded), Valid: true}
		bindingDigest = record.Activation.Identity().String()
	}
	encoded, err := json.Marshal(struct {
		Phase         plugin.CommandPhase `json:"phase"`
		Binding       string              `json:"binding"`
		BindingDigest string              `json:"bindingDigest,omitzero"`
	}{record.Phase, binding.String, bindingDigest})
	if err != nil {
		return err
	}
	request, err := json.Marshal(struct {
		Kind     string            `json:"kind"`
		Identity string            `json:"identity"`
		Digest   framevalue.Digest `json:"digest"`
	}{"plugin.command", record.ID, framevalue.Hash(encoded)})
	if err != nil {
		return err
	}
	return s.commit(ctx, request, func(ctx context.Context) error {
		return receipt(ctx, func(tx context.Context) (struct{}, error) {
			return struct{}{}, s.save(tx, command, binding)
		})
	})
}

func (s *pluginCommandStore) save(ctx context.Context, command *plugin.Command, binding sql.NullString) error {
	r := command.Snapshot()
	return s.db.write(ctx, func(ctx context.Context) error {
		previous, found, err := s.Get(ctx, r.ID)
		if err != nil {
			return err
		}
		var retiredAt sql.NullInt64
		if r.Phase == plugin.CommandRetired {
			retiredAt = sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true}
		}
		if found {
			if !previous.SameBinding(command) {
				return plugin.ErrCommandConflict
			}
			_, err = s.db.connection(ctx).ExecContext(ctx, `UPDATE plugin_commands SET phase=?,retired_at=COALESCE(retired_at,?) WHERE id=?`, r.Phase, retiredAt, r.ID)
			return err
		}
		if r.Phase != plugin.CommandPrepared && (r.Phase != plugin.CommandRetired || binding.Valid) {
			return plugin.ErrInvalid
		}
		db := s.db.connection(ctx)
		var bindingDigest sql.NullString
		if binding.Valid {
			digest, err := recordPluginBinding(ctx, db, r.Activation)
			if err != nil {
				return err
			}
			bindingDigest = sql.NullString{String: digest.String(), Valid: true}
		}
		_, err = db.ExecContext(ctx, `INSERT INTO plugin_commands(id,binding_json,binding_digest,phase,retired_at) VALUES(?,?,?,?,?)`,
			r.ID, binding, bindingDigest, r.Phase, retiredAt)
		if err != nil {
			return err
		}
		// Only public commands reserve the caller's key. Internal provider
		// invocations may participate in a different command's transaction.
		origin := operation.OriginatingCommand(ctx)
		if origin.PluginID != r.ID || origin.PluginKey == "" {
			return nil
		}
		result, err := db.ExecContext(ctx, `INSERT INTO idempotency_records(key,kind,method,request_id,decided_at,plugin_id,fingerprint)
            VALUES(?,?,?,?,?,?,?) ON CONFLICT(key) DO NOTHING`, origin.PluginKey, idempotencyPlugin, origin.Method, origin.RequestID, time.Now().UnixMilli(), r.ID, origin.Fingerprint)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return plugin.ErrCommandConflict
		}
		return nil
	})
}

func pendingCommandCondition() string {
	phases := plugin.PendingCommandPhases()
	names := make([]string, len(phases))
	for index, phase := range phases {
		names[index] = string(phase)
	}
	return "command.phase IN ('" + strings.Join(names, "','") + "')"
}

func (s *pluginCommandStore) SuccessfulIDs(ctx context.Context, method string) ([]string, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]string, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT id FROM plugin_commands WHERE phase=? AND json_extract(binding_json,'$.method')=? ORDER BY id`, plugin.CommandSucceeded, method)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			out = append(out, id)
		}
		return out, rows.Err()
	})
}

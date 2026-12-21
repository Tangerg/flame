package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func recordPluginBinding(ctx context.Context, db sqlite.Executor, activation plugin.Activation) (framevalue.Digest, error) {
	if err := activation.Validate(); err != nil {
		return framevalue.Digest{}, err
	}
	digest := activation.Identity()
	result, err := db.ExecContext(ctx, `INSERT INTO plugin_binding_records(digest,canonical) VALUES(?,?)
		ON CONFLICT(digest) DO NOTHING`, digest.String(), activation.Canonical().String())
	if err != nil {
		return framevalue.Digest{}, err
	}
	inserted, err := result.RowsAffected()
	if err != nil || inserted == 0 {
		return digest, err
	}
	for _, unit := range activation.Binding().Units {
		source := unit.Source
		if _, err := db.ExecContext(ctx, `INSERT INTO plugin_binding_units(binding_digest,installation_id,release_digest,unit_id)
			VALUES(?,?,?,?)`, digest.String(), source.InstallationID.String(), source.Release.String(), source.UnitID.String()); err != nil {
			return framevalue.Digest{}, err
		}
	}
	return digest, nil
}

func readPluginBinding(digest, canonical string) (framehost.BindingSnapshot, error) {
	body := []byte(canonical)
	if framevalue.Hash(body).String() != digest {
		return framehost.BindingSnapshot{}, fmt.Errorf("sqlite: original plugin binding %s differs from its identity", digest)
	}
	return framehost.ParseBinding(body)
}

func readPluginActivation(digest, canonical string) (plugin.Activation, error) {
	binding, err := readPluginBinding(digest, canonical)
	if err != nil {
		return plugin.Activation{}, err
	}
	return plugin.NewActivation(binding)
}

// An observed command may still read its private receipt through the accepted
// graph. Only pending work retains release content or needs startup restoration.
func (b *Bundle) AcceptedBinding(ctx context.Context, digest framevalue.Digest) (framehost.BindingSnapshot, bool, error) {
	return scopedPair(ctx, b.db.read, func(ctx context.Context) (framehost.BindingSnapshot, bool, error) {
		var canonical string
		err := b.db.connection(ctx).QueryRowContext(ctx, `SELECT record.canonical
			FROM plugin_binding_records record
			WHERE record.digest=? AND (
				EXISTS (SELECT 1 FROM pending_plugin_binding_digests WHERE binding_digest=record.digest)
				OR EXISTS (SELECT 1 FROM plugin_commands WHERE binding_digest=record.digest AND phase IN (?,?))
			)`, digest.String(), plugin.CommandSucceeded, plugin.CommandRefused).Scan(&canonical)
		if errors.Is(err, sql.ErrNoRows) {
			return framehost.BindingSnapshot{}, false, nil
		}
		if err != nil {
			return framehost.BindingSnapshot{}, false, err
		}
		binding, err := readPluginBinding(digest.String(), canonical)
		return binding, err == nil, err
	})
}

func (b *Bundle) RetainedBindingsForUnits(ctx context.Context, units []frame.UnitRef) ([]framehost.BindingSnapshot, error) {
	if len(units) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(units)*3)
	for _, unit := range units {
		args = append(args, unit.InstallationID.String(), unit.Release.String(), unit.UnitID.String())
	}
	values := strings.TrimSuffix(strings.Repeat("(?,?,?),", len(units)), ",")
	return scopedValue(ctx, b.db.read, func(ctx context.Context) ([]framehost.BindingSnapshot, error) {
		rows, err := b.db.connection(ctx).QueryContext(ctx, `WITH requested(installation_id,release_digest,unit_id) AS (VALUES `+values+`),
			matching AS (
				SELECT DISTINCT units.binding_digest
				FROM plugin_binding_units units JOIN requested USING (installation_id,release_digest,unit_id)
			)
			SELECT record.digest,record.canonical FROM matching
			JOIN pending_plugin_binding_digests pending USING (binding_digest)
			JOIN plugin_binding_records record ON record.digest=matching.binding_digest
			ORDER BY record.digest`, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var bindings []framehost.BindingSnapshot
		for rows.Next() {
			var digest, canonical string
			if err := rows.Scan(&digest, &canonical); err != nil {
				return nil, err
			}
			binding, err := readPluginBinding(digest, canonical)
			if err != nil {
				return nil, err
			}
			bindings = append(bindings, binding)
		}
		return bindings, rows.Err()
	})
}

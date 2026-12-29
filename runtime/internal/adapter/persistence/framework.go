package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	framehost "github.com/Tangerg/frame/runtime/host"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const flameOwner = "flame"

func openFrameworkDatabase(ctx context.Context, path string, validateDirectory func() error) (*database, *InstallationStore, error) {
	db := &database{validateDirectory: validateDirectory}
	installations := newInstallationStore(newReleaseStore(db))
	store, err := framesqlite.Open(ctx, framesqlite.Config{
		Path: path, Admission: framehost.NewAdmission(),
		Owners: []framesqlite.OwnerSchema{{
			ID: flameOwner, Statements: currentSchema(), References: referencedPluginReleases,
			ProjectInstallation: installations.projectInstallation, ReclaimSettledOnCapacity: true,
		}},
	})
	if err != nil {
		return nil, nil, err
	}
	db.store = store
	db.owner, err = store.Owner(flameOwner)
	if err == nil {
		err = store.Admission().RegisterUseOwner(db.owner.UseOwner())
	}
	if err != nil {
		return nil, nil, errors.Join(err, store.Close())
	}
	return db, installations, nil
}

func (s *InstallationStore) Recover(ctx context.Context) ([]framehost.InstallationRecord, error) {
	records, err := s.db.store.Installations(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.db.owner.RecoverPrepared(ctx); err != nil {
		return nil, err
	}
	return records, nil
}

func referencedPluginReleases(ctx context.Context, reader framesqlite.Reader, installation frame.InstallationID) ([]framevalue.Digest, error) {
	rows, err := reader.QueryContext(ctx, `SELECT DISTINCT digest FROM executor_checkpoint_plugins WHERE installation_id=? ORDER BY digest`, installation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var releases []framevalue.Digest
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		release, err := framevalue.ParseDigest(text)
		if err != nil {
			return nil, fmt.Errorf("persistence: decode retained release for installation %s: %w", installation, err)
		}
		releases = append(releases, release)
	}
	return releases, rows.Err()
}

func (s *InstallationStore) projectInstallation(ctx context.Context, executor framesqlite.Executor, change framehost.InstallationChange) error {
	intent, ok := change.Intent.(plugins.InstallationIntent)
	if !ok {
		return fmt.Errorf("persistence: installation change carries %T instead of a Flame intent", change.Intent)
	}
	return s.db.withExecutor(ctx, executor, func(ctx context.Context) error {
		released, err := s.writeInstallationProjection(ctx, executor, change, intent)
		if err != nil {
			return err
		}
		return intent.Settle(ctx, change, released)
	})
}

func (s *InstallationStore) writeInstallationProjection(ctx context.Context, executor framesqlite.Executor, change framehost.InstallationChange, intent plugins.InstallationIntent) ([]framevalue.Digest, error) {
	if change.After == nil {
		var staged sql.NullString
		if err := executor.QueryRowContext(ctx, `DELETE FROM plugin_installations WHERE id=? AND version=? AND enabled=0 RETURNING staged_digest`, change.Before.ID, intent.ExpectedVersion).Scan(&staged); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, plugin.ErrStale
			}
			return nil, fmt.Errorf("persistence: remove plugin installation %s: %w", change.Before.ID, err)
		}
		released := []framevalue.Digest{change.Before.Release}
		if staged.Valid {
			digest, err := framevalue.ParseDigest(staged.String)
			if err != nil {
				return nil, fmt.Errorf("persistence: decode removed staged release: %w", err)
			}
			released = append(released, digest)
		}
		return released, nil
	}
	record, err := plugins.DecodeFrameworkConfiguration(*change.After)
	if err != nil {
		return nil, err
	}
	var selectedBefore *framevalue.Digest
	if change.Before == nil || change.Before.Release != record.Selected {
		release, err := intent.Release(record.Selected)
		if err != nil {
			return nil, err
		}
		if err := s.releases.record(ctx, release); err != nil {
			return nil, err
		}
	}
	if change.Before != nil {
		selectedBefore = &change.Before.Release
	}
	if err := s.projectRecord(ctx, record, selectedBefore, intent); err != nil {
		return nil, err
	}
	if selectedBefore != nil && *selectedBefore != record.Selected {
		return []framevalue.Digest{*selectedBefore}, nil
	}
	return nil, nil
}

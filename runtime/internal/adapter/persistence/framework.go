package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const flameOwner = "flame"

func openFrameworkDatabase(ctx context.Context, path string) (sqlite.Store, framehost.Admission, *InstallationStore, error) {
	admission := framehost.NewAdmission()
	owner := &frameworkOwner{}
	store, err := sqlite.Open(ctx, sqlite.Config{
		Path: path, Admission: admission,
		Owners: []sqlite.OwnerSchema{{
			ID: flameOwner, Statements: currentSchema(), References: referencedPluginReleases,
			ProjectInstallation: owner.projectInstallation, ReclaimSettledOnCapacity: true,
		}},
	})
	if err != nil {
		if store.Valid() {
			err = errors.Join(err, store.Close())
		}
		return sqlite.Store{}, framehost.Admission{}, nil, err
	}
	owner.db, err = newDatabase(store, admission)
	if err != nil {
		return sqlite.Store{}, framehost.Admission{}, nil, errors.Join(err, store.Close())
	}
	owner.installations = newInstallationStore(newReleaseStore(owner.db, store))
	useOwner, err := store.Owner(flameOwner)
	if err == nil {
		err = admission.RegisterUseOwner(useOwner.UseOwner())
	}
	if err != nil {
		return sqlite.Store{}, framehost.Admission{}, nil, errors.Join(err, store.Close())
	}
	return store, admission, owner.installations, nil
}

type frameworkOwner struct {
	db            *database
	installations *InstallationStore
}

func referencedPluginReleases(ctx context.Context, reader sqlite.Reader, installation frame.InstallationID) ([]framevalue.Digest, error) {
	rows, err := reader.QueryContext(ctx, `SELECT digest FROM pending_plugin_release_references WHERE installation_id=? ORDER BY digest`, installation)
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
			return nil, fmt.Errorf("sqlite: decode retained release for installation %s: %w", installation, err)
		}
		releases = append(releases, release)
	}
	return releases, rows.Err()
}

func (o *frameworkOwner) projectInstallation(ctx context.Context, executor sqlite.Executor, change framehost.InstallationChange) error {
	intent, ok := change.Intent.(plugins.InstallationIntent)
	if !ok {
		return fmt.Errorf("sqlite: installation change carries %T instead of a Flame intent", change.Intent)
	}
	return o.db.withExecutor(ctx, executor, func(ctx context.Context) error {
		released, err := o.writeInstallationProjection(ctx, executor, change, intent)
		if err != nil {
			return err
		}
		return intent.Settle(ctx, change, released)
	})
}

func (o *frameworkOwner) writeInstallationProjection(ctx context.Context, executor sqlite.Executor, change framehost.InstallationChange, intent plugins.InstallationIntent) ([]framevalue.Digest, error) {
	if change.After == nil {
		var staged sql.NullString
		if err := executor.QueryRowContext(ctx, `DELETE FROM plugin_installations WHERE id=? AND version=? AND enabled=0 RETURNING staged_digest`, change.Before.ID, intent.ExpectedVersion).Scan(&staged); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, plugin.ErrStale
			}
			return nil, fmt.Errorf("sqlite: remove plugin installation %s: %w", change.Before.ID, err)
		}
		released := []framevalue.Digest{change.Before.Release}
		if staged.Valid {
			digest, err := framevalue.ParseDigest(staged.String)
			if err != nil {
				return nil, fmt.Errorf("sqlite: decode removed staged release: %w", err)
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
		if err := o.installations.releases.record(ctx, release); err != nil {
			return nil, err
		}
	}
	if change.Before != nil {
		selectedBefore = &change.Before.Release
	}
	if err := o.installations.projectRecord(ctx, record, selectedBefore, intent.ExpectedVersion, intent.Management); err != nil {
		return nil, err
	}
	if selectedBefore != nil && *selectedBefore != record.Selected {
		return []framevalue.Digest{*selectedBefore}, nil
	}
	return nil, nil
}

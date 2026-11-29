package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"

	framehost "github.com/Tangerg/frame/host"
	"github.com/Tangerg/frame/sqlite"
	framevalue "github.com/Tangerg/frame/value"
)

const flameOwner = "flame"

func openFrameworkDatabase(ctx context.Context, path string) (sqlite.Store, framehost.Admission, *InstallationStore, error) {
	admission := framehost.NewAdmission()
	owner := &frameworkOwner{admission: admission}
	store, err := sqlite.Open(ctx, sqlite.Config{
		Path: path, Admission: admission,
		Owners: []sqlite.OwnerSchema{{
			ID: flameOwner, Statements: currentSchema(),
			References: owner.references, ProjectInstallation: owner.projectInstallation,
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
	owner.installations = newInstallationStore(newReleaseStore(owner.db))
	useOwner, err := store.Owner(flameOwner)
	if err == nil {
		err = admission.RegisterUseOwner(useOwner)
	}
	if err != nil {
		return sqlite.Store{}, framehost.Admission{}, nil, errors.Join(err, store.Close())
	}
	return store, admission, owner.installations, nil
}

type frameworkOwner struct {
	db            *database
	admission     framehost.Admission
	installations *InstallationStore
}

func (o *frameworkOwner) references(ctx context.Context, executor sqlite.Reader, installation framehost.InstallationID) ([]framevalue.Digest, error) {
	var releases []framevalue.Digest
	err := o.db.withReader(ctx, executor, func(ctx context.Context) error {
		checkpoints, err := newExecutorCheckpointStore(o.db, o.admission).PendingCheckpointDependencies(ctx)
		if err != nil {
			return err
		}
		commands, err := pendingCommandDependencies(ctx, o.db)
		if err != nil {
			return err
		}
		for _, dependency := range append(checkpoints, commands...) {
			if dependency.InstallationID.Host() == installation {
				releases = append(releases, dependency.Digest)
			}
		}
		return nil
	})
	return releases, err
}

func (o *frameworkOwner) projectInstallation(ctx context.Context, executor sqlite.Executor, change framehost.InstallationChange) error {
	return o.db.withExecutor(ctx, executor, func(ctx context.Context) error {
		released, err := o.writeInstallationProjection(ctx, executor, change)
		if err != nil {
			return err
		}
		return plugins.SettleInstallationCommit(ctx, change, released)
	})
}

func (o *frameworkOwner) writeInstallationProjection(ctx context.Context, executor sqlite.Executor, change framehost.InstallationChange) ([]framevalue.Digest, error) {
	if change.After == nil {
		var staged sql.NullString
		if err := executor.QueryRowContext(ctx, `DELETE FROM plugin_installations WHERE id=? RETURNING staged_digest`, change.Before.ID).Scan(&staged); err != nil {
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
	if change.Before == nil {
		release, err := plugins.PreparedInstallationRelease(ctx, record.Selected)
		if err != nil {
			return nil, err
		}
		if err := o.installations.releases.record(ctx, release); err != nil {
			return nil, err
		}
	} else {
		selectedBefore = &change.Before.Release
	}
	if err := o.installations.projectRecord(ctx, record, selectedBefore); err != nil {
		return nil, err
	}
	if selectedBefore != nil && *selectedBefore != record.Selected {
		return []framevalue.Digest{*selectedBefore}, nil
	}
	return nil, nil
}

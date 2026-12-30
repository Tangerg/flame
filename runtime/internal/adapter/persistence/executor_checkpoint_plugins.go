package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (s *ExecutorCheckpointStore) replacePlugins(ctx context.Context, checkpoint runs.ExecutorCheckpoint) error {
	db := s.db.connection(ctx)
	if _, err := db.ExecContext(ctx, `DELETE FROM executor_checkpoint_plugins WHERE run_id=?`, checkpoint.RunID); err != nil {
		return fmt.Errorf("persistence: replace executor checkpoint %q plugins: %w", checkpoint.RunID, err)
	}
	for _, release := range checkpoint.Plugins {
		if _, err := db.ExecContext(ctx, `INSERT INTO executor_checkpoint_plugins(run_id,installation_id,digest)
			VALUES(?,?,?)`, checkpoint.RunID, release.InstallationID.String(), release.Digest.String()); err != nil {
			return fmt.Errorf("persistence: record executor checkpoint %q plugin: %w", checkpoint.RunID, err)
		}
	}
	return nil
}

func checkpointPlugins(ctx context.Context, db *database, rootID identity.RunID) ([]plugin.Dependency, error) {
	rows, err := db.connection(ctx).QueryContext(ctx, `SELECT installation_id,digest FROM executor_checkpoint_plugins
		WHERE run_id=? ORDER BY installation_id,digest`, rootID)
	if err != nil {
		return nil, fmt.Errorf("persistence: load executor checkpoint %q plugins: %w", rootID, err)
	}
	defer rows.Close()
	var releases []plugin.Dependency
	for rows.Next() {
		var installation, digest string
		if err := rows.Scan(&installation, &digest); err != nil {
			return nil, fmt.Errorf("persistence: scan executor checkpoint %q plugin: %w", rootID, err)
		}
		var release plugin.Dependency
		if release.InstallationID, err = identity.ParseInstallation(installation); err != nil {
			return nil, fmt.Errorf("persistence: decode executor checkpoint %q plugin: %w", rootID, err)
		}
		if release.Digest, err = framevalue.ParseDigest(digest); err != nil {
			return nil, fmt.Errorf("persistence: decode executor checkpoint %q plugin: %w", rootID, err)
		}
		releases = append(releases, release)
	}
	return releases, rows.Err()
}

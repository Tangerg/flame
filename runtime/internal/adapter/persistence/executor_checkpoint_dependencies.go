package persistence

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	framevalue "github.com/Tangerg/frame/value"
)

const pendingCheckpointCondition = `EXISTS (
	SELECT 1 FROM runs WHERE runs.session_id=checkpoint.session_id AND runs.state <> '` + string(rundomain.Finished) + `'
)`

func (s *ExecutorCheckpointStore) replaceReferences(ctx context.Context, checkpoint runs.ExecutorCheckpoint) error {
	db := s.db.connection(ctx)
	if _, err := db.ExecContext(ctx, `DELETE FROM executor_checkpoint_bindings WHERE root_member_id=?`, checkpoint.RootMemberID); err != nil {
		return err
	}
	for index, activation := range checkpoint.Bindings {
		if _, err := plugins.DecodeActivation(activation); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO executor_checkpoint_bindings(root_member_id,position,binding_json) VALUES(?,?,?)`, checkpoint.RootMemberID, index, activation.Binding.String()); err != nil {
			return err
		}
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM executor_checkpoint_release_references WHERE root_member_id=?`, checkpoint.RootMemberID); err != nil {
		return fmt.Errorf("sqlite: replace executor checkpoint %q dependencies: %w", checkpoint.RootMemberID, err)
	}
	for _, dependency := range checkpoint.Dependencies() {
		direct := slices.Contains(checkpoint.Resources, dependency)
		if _, err := db.ExecContext(ctx, `INSERT INTO executor_checkpoint_release_references(root_member_id,installation_id,digest,direct_resource)
			VALUES(?,?,?,?)`, checkpoint.RootMemberID, dependency.InstallationID.String(), dependency.Digest.String(), direct); err != nil {
			return fmt.Errorf("sqlite: record executor checkpoint %q dependency: %w", checkpoint.RootMemberID, err)
		}
	}
	return nil
}

func checkpointResourceReferences(ctx context.Context, db *database, rootID string) ([]plugin.Dependency, error) {
	rows, err := db.connection(ctx).QueryContext(ctx, `SELECT installation_id,digest FROM executor_checkpoint_release_references
			WHERE root_member_id=? AND direct_resource ORDER BY installation_id,digest`, rootID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: load executor checkpoint %q dependencies: %w", rootID, err)
	}
	defer rows.Close()
	var dependencies []plugin.Dependency
	for rows.Next() {
		var installation, digest string
		if err := rows.Scan(&installation, &digest); err != nil {
			return nil, fmt.Errorf("sqlite: scan executor checkpoint %q dependency: %w", rootID, err)
		}
		var dependency plugin.Dependency
		if dependency.InstallationID, err = identity.ParseInstallation(installation); err != nil {
			return nil, fmt.Errorf("sqlite: decode executor checkpoint %q dependency: %w", rootID, err)
		}
		if dependency.Digest, err = framevalue.ParseDigest(digest); err != nil {
			return nil, fmt.Errorf("sqlite: decode executor checkpoint %q dependency: %w", rootID, err)
		}
		dependencies = append(dependencies, dependency)
	}
	return dependencies, rows.Err()
}

func checkpointReferences(ctx context.Context, db *database, root string) ([]plugin.Activation, []plugin.Dependency, error) {
	resources, err := checkpointResourceReferences(ctx, db, root)
	if err != nil {
		return nil, nil, err
	}
	bindings, err := readCheckpointBindings(ctx, db, `SELECT binding_json FROM executor_checkpoint_bindings WHERE root_member_id=? ORDER BY position`, root)
	return bindings, resources, err
}

func pendingCheckpointBindings(ctx context.Context, db *database) ([]plugin.Activation, error) {
	return readCheckpointBindings(ctx, db, `SELECT binding.binding_json
		FROM executor_checkpoint_bindings binding
		JOIN executor_checkpoints checkpoint USING (root_member_id)
		WHERE `+pendingCheckpointCondition+` ORDER BY checkpoint.root_member_id,binding.position`)
}

func readCheckpointBindings(ctx context.Context, db *database, query string, args ...any) ([]plugin.Activation, error) {
	rows, err := db.connection(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bindings []plugin.Activation
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		binding, err := plugins.ReadActivation([]byte(data))
		if err != nil {
			return nil, err
		}
		bindings = append(bindings, binding)
	}
	return bindings, rows.Err()
}

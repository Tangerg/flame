package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type storedMaintainer struct {
	Installation string `json:"installationId"`
	Digest       string `json:"digest"`
	Contribution string `json:"contribution"`
}

func (s storedMaintainer) restore() (runs.Maintainer, error) {
	installation, err := identity.ParseInstallation(s.Installation)
	if err != nil {
		return runs.Maintainer{}, err
	}
	digest, err := framevalue.ParseDigest(s.Digest)
	if err != nil {
		return runs.Maintainer{}, err
	}
	contribution, err := plugin.ParseContributionID(s.Contribution)
	if err != nil {
		return runs.Maintainer{}, err
	}
	return runs.Maintainer{
		Release:      plugin.Dependency{InstallationID: installation, Digest: digest},
		Contribution: contribution,
	}, nil
}

func (r *RunStore) CaptureMaintenance(ctx context.Context, plan runs.MaintenancePlan) error {
	stored := make([]storedMaintainer, len(plan.Maintainers))
	for i, source := range plan.Maintainers {
		stored[i] = storedMaintainer{
			Installation: source.Release.InstallationID.String(),
			Digest:       source.Release.Digest.String(),
			Contribution: source.Contribution.String(),
		}
	}
	sources, err := encodeStoredJSON(stored)
	if err != nil {
		return err
	}
	return r.db.write(ctx, func(ctx context.Context) error {
		_, err := r.db.connection(ctx).ExecContext(ctx, `INSERT INTO run_maintenance
			(run_id, workspace, project_id, message_count, transcript, maintainers)
			VALUES (?, ?, ?, ?, ?, ?)`,
			plan.RunID, plan.Workspace, plan.Project, plan.MessageCount, plan.Transcript, string(sources))
		if err != nil {
			return fmt.Errorf("sqlite: capture maintenance for Run %q: %w", plan.RunID, err)
		}
		return nil
	})
}

func (r *RunStore) PendingMaintenance(ctx context.Context, runID identity.RunID) (runs.MaintenancePlan, bool, error) {
	return scopedPair(ctx, r.db.read, func(ctx context.Context) (runs.MaintenancePlan, bool, error) {
		plan := runs.MaintenancePlan{RunID: runID}
		var sources string
		err := r.db.connection(ctx).QueryRowContext(ctx, `SELECT r.session_id, m.workspace, m.project_id,
			m.message_count, m.transcript, m.maintainers
			FROM run_maintenance m JOIN runs r ON r.run_id=m.run_id WHERE m.run_id=?`, runID).
			Scan(&plan.SessionID, &plan.Workspace, &plan.Project, &plan.MessageCount, &plan.Transcript, &sources)
		if errors.Is(err, sql.ErrNoRows) {
			return runs.MaintenancePlan{}, false, nil
		}
		if err != nil {
			return runs.MaintenancePlan{}, false, fmt.Errorf("sqlite: read maintenance for Run %q: %w", runID, err)
		}
		var stored []storedMaintainer
		if err := decodeStoredJSON([]byte(sources), &stored); err != nil {
			return runs.MaintenancePlan{}, false, fmt.Errorf("sqlite: read maintainers for Run %q: %w", runID, err)
		}
		for _, source := range stored {
			maintainer, err := source.restore()
			if err != nil {
				return runs.MaintenancePlan{}, false, fmt.Errorf("sqlite: restore maintainer for Run %q: %w", runID, err)
			}
			plan.Maintainers = append(plan.Maintainers, maintainer)
		}
		return plan, true, nil
	})
}

func (r *RunStore) MaintenanceRuns(ctx context.Context) ([]identity.RunID, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]identity.RunID, error) {
		rows, err := r.db.connection(ctx).QueryContext(ctx, `SELECT m.run_id
			FROM run_maintenance m JOIN runs r ON r.run_id=m.run_id ORDER BY r.finished_at, m.run_id`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var ids []identity.RunID
		for rows.Next() {
			var id identity.RunID
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		return ids, rows.Err()
	})
}

func (r *RunStore) AdvanceMaintenance(ctx context.Context, runID identity.RunID, remaining int) error {
	return r.db.write(ctx, func(ctx context.Context) error {
		query := `UPDATE run_maintenance SET maintainers=json_remove(maintainers, '$[0]')
			WHERE run_id=? AND json_array_length(maintainers)=?`
		if remaining == 1 {
			query = `DELETE FROM run_maintenance WHERE run_id=? AND json_array_length(maintainers)=?`
		}
		result, err := r.db.connection(ctx).ExecContext(ctx, query, runID, remaining)
		if err != nil {
			return err
		}
		advanced, err := rowsAffected(result)
		if err != nil {
			return err
		}
		if !advanced {
			return fmt.Errorf("sqlite: maintenance for Run %q no longer owns its next contribution", runID)
		}
		return nil
	})
}

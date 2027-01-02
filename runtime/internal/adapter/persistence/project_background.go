package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/projects"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

func (r *RunStore) RecordProjectBackground(ctx context.Context, opened run.Run, source project.BackgroundSource) error {
	return r.db.write(ctx, func(ctx context.Context) error {
		db := r.db.connection(ctx)
		var attached string
		err := db.QueryRowContext(ctx, `SELECT COALESCE(project_id,'') FROM sessions WHERE id=?`, opened.SessionID()).Scan(&attached)
		if err != nil {
			return err
		}
		if attached != source.ProjectID.String() {
			return fmt.Errorf("%w: the captured project does not own the run's session", project.ErrInvalid)
		}
		policy, active, admitted, err := backgroundAvailability(ctx, db, source.ProjectID, opened.CreatedAt())
		if err != nil {
			return err
		}
		if !policy.AllowsRun(active, admitted) {
			return project.ErrBackgroundCapacity
		}
		_, err = db.ExecContext(ctx, `INSERT INTO project_background_runs
			(run_id, project_id, session_id, installation_id, release_digest, contribution, contract, contract_digest, source_name, source_id, source_version, title, admitted_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, opened.ID(), source.ProjectID, opened.SessionID(), source.InstallationID,
			source.Release, source.Contribution, source.Contract, source.ContractDigest, source.Name, source.ID, source.Version, source.Title, opened.CreatedAt().UnixNano())
		if isUniqueViolation(err) {
			return project.ErrOccurrenceAdmitted
		}
		return err
	})
}

func backgroundAvailability(ctx context.Context, db framesqlite.Executor, id identity.ProjectID, now time.Time) (policy project.BackgroundPolicy, active, admittedToday int, err error) {
	policy = project.DefaultBackgroundPolicy()
	err = db.QueryRowContext(ctx, `SELECT revision, paused, max_active, max_daily_runs
		FROM project_background_policy WHERE project_id = ?`, id).
		Scan(&policy.Revision, &policy.Paused, &policy.MaxActive, &policy.MaxDailyRuns)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return policy, 0, 0, err
	}
	start, end := project.DailyWindow(now)
	err = db.QueryRowContext(ctx, `SELECT
		COUNT(CASE WHEN r.outcome = '' THEN 1 END),
		COUNT(CASE WHEN b.admitted_at >= ? AND b.admitted_at < ? THEN 1 END)
		FROM project_background_runs b LEFT JOIN runs r ON b.retired_ending IS NULL AND r.run_id = b.run_id
		WHERE b.project_id = ?`, start.UnixNano(), end.UnixNano(), id).Scan(&active, &admittedToday)
	return policy, active, admittedToday, err
}

func (s *ProjectStore) Background(ctx context.Context, id identity.ProjectID, now time.Time, read projects.BackgroundRead) (projects.BackgroundActivity, error) {
	var activity projects.BackgroundActivity
	err := s.db.read(ctx, func(ctx context.Context) error {
		if _, err := s.Get(ctx, id); err != nil {
			return err
		}
		db := s.db.connection(ctx)
		var err error
		activity.Policy, activity.Active, activity.AdmittedToday, err = backgroundAvailability(ctx, db, id, now)
		if err != nil {
			return err
		}
		_, activity.DailyResetAt = project.DailyWindow(now)
		query := `SELECT b.installation_id, b.release_digest, b.contribution,b.contract,b.contract_digest, b.source_name, b.source_id, b.source_version, b.title, b.session_id, b.run_id,
 COALESCE(r.state,?), COALESCE(r.ending,b.retired_ending),b.admitted_at
 FROM project_background_runs b LEFT JOIN runs r ON b.retired_ending IS NULL AND r.run_id = b.run_id
 WHERE b.project_id = ?`
		args := []any{string(run.Finished), id}
		if !read.AfterRun.IsZero() {
			query += ` AND (b.admitted_at,b.run_id)<(?,?)`
			args = append(args, read.AfterAdmission.UnixNano(), read.AfterRun)
		}
		query += ` ORDER BY b.admitted_at DESC, b.run_id DESC LIMIT ?`
		args = append(args, read.Limit)
		rows, err := db.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			row := projects.BackgroundRun{BackgroundSource: project.BackgroundSource{BackgroundEvent: project.BackgroundEvent{ProjectID: id}}}
			var admittedAt int64
			var status string
			var ending *runEndingRow
			if err := rows.Scan(&row.InstallationID, &row.Release, &row.Contribution, &row.Contract, &row.ContractDigest, &row.Name, &row.ID, &row.Version, &row.Title, &row.SessionID, &row.RunID,
				&status, runEnding.Into(&ending), &admittedAt); err != nil {
				return err
			}
			row.Status, err = parseRunState(status)
			if err != nil {
				return fmt.Errorf("persistence: background run %q: %w", row.RunID, err)
			}
			if ending != nil {
				row.Ending, err = ending.ending()
				if err != nil {
					return err
				}
			}
			row.AdmittedAt = time.Unix(0, admittedAt).UTC()
			activity.Recent.Rows = append(activity.Recent.Rows, row)
		}
		return rows.Err()
	})
	return activity, err
}

func (s *ProjectStore) SetBackground(ctx context.Context, id identity.ProjectID, policy project.BackgroundPolicy) (project.BackgroundPolicy, error) {
	if err := policy.Validate(); err != nil {
		return project.BackgroundPolicy{}, err
	}
	expected := policy.Revision
	policy.Revision++
	err := s.db.write(ctx, func(ctx context.Context) error {
		if _, err := s.Get(ctx, id); err != nil {
			return err
		}
		db := s.db.connection(ctx)
		var result sql.Result
		var err error
		if expected == 0 {
			result, err = db.ExecContext(ctx, `INSERT INTO project_background_policy
				(project_id, revision, paused, max_active, max_daily_runs) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT(project_id) DO NOTHING`, id, policy.Revision, policy.Paused, policy.MaxActive, policy.MaxDailyRuns)
		} else {
			result, err = db.ExecContext(ctx, `UPDATE project_background_policy
				SET revision = ?, paused = ?, max_active = ?, max_daily_runs = ?
				WHERE project_id = ? AND revision = ?`, policy.Revision, policy.Paused, policy.MaxActive, policy.MaxDailyRuns, id, expected)
		}
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err == nil && updated != 1 {
			return project.ErrRevisionConflict
		}
		return err
	})
	return policy, err
}

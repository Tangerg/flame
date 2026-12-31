package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

// ScheduleStore keeps definitions and their firings. Its writes join the
// transaction that the caller composes them in.
type ScheduleStore struct {
	db framesqlite.Database
}

func NewScheduleStore(db framesqlite.Database) *ScheduleStore {
	return &ScheduleStore{db: db}
}

const scheduleColumns = `id, title, instructions, cwd, workspace_id, project_id, provider, model, reasoning_effort, cron, time_zone, next_run_at, created_at, revision`

func (s *ScheduleStore) Insert(ctx context.Context, scheduled schedule.Schedule) error {
	state := scheduled.Snapshot()
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		if _, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO schedules(`+scheduleColumns+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			state.ID, state.Title, state.Instructions, state.CWD, state.WorkspaceID, state.ProjectID,
			state.ModelSelection.Provider(), state.ModelSelection.Model(), state.ModelSelection.ReasoningEffort(), state.Cron, state.TimeZone,
			nullableMillis(state.NextRunAt), state.CreatedAt.UnixMilli(), state.Revision); err != nil {
			return fmt.Errorf("sqlite: create schedule: %w", err)
		}
		return nil
	})
}

func (s *ScheduleStore) Update(ctx context.Context, scheduled schedule.Schedule) error {
	state := scheduled.Snapshot()
	return s.change(ctx, state.ID, `UPDATE schedules
		SET title = ?, instructions = ?, cwd = ?, workspace_id = ?, project_id = ?, provider = ?, model = ?, reasoning_effort = ?, cron = ?, time_zone = ?, next_run_at = ?, revision = ?
		WHERE id = ?`,
		state.Title, state.Instructions, state.CWD, state.WorkspaceID, state.ProjectID,
		state.ModelSelection.Provider(), state.ModelSelection.Model(), state.ModelSelection.ReasoningEffort(), state.Cron, state.TimeZone,
		nullableMillis(state.NextRunAt), state.Revision, state.ID)
}

func (s *ScheduleStore) Delete(ctx context.Context, id string) error {
	return s.change(ctx, id, `DELETE FROM schedules WHERE id = ?`, id)
}

func (s *ScheduleStore) change(ctx context.Context, id, statement string, args ...any) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := s.db.Executor(ctx).ExecContext(ctx, statement, args...)
		if err != nil {
			return fmt.Errorf("sqlite: change schedule %q: %w", id, err)
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return errors.Join(err, fmt.Errorf("sqlite: change schedule %q: %w", id, schedule.ErrNotFound))
		}
		return nil
	})
}

// Get reads the definition and whether its last change is still waiting
// for Runtime. A manual run does not have to wait for an automatic one.
func (s *ScheduleStore) Get(ctx context.Context, id string) (schedule.Schedule, bool, error) {
	if err := schedule.ValidateID(id); err != nil {
		return schedule.Schedule{}, false, err
	}
	const query = `SELECT ` + scheduleColumns + `, EXISTS (
		SELECT 1 FROM firings WHERE schedule_id = schedules.id AND ` + waitingOccurrence + ` AND withdrawn_by IS NOT NULL
	) FROM schedules WHERE id = ?`
	var scheduled schedule.Schedule
	var withdrawing bool
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		var err error
		scheduled, err = scanSchedule(func(columns ...any) error {
			return reader.QueryRowContext(ctx, query, id).Scan(append(columns, &withdrawing)...)
		})
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return schedule.Schedule{}, false, schedule.ErrNotFound
	}
	if err != nil {
		return schedule.Schedule{}, false, fmt.Errorf("sqlite: read schedule %q: %w", id, err)
	}
	return scheduled, withdrawing, nil
}

// Due lists the schedules whose occurrence can be captured now.
func (s *ScheduleStore) Due(ctx context.Context, now time.Time) ([]schedule.Schedule, error) {
	const query = `SELECT ` + scheduleColumns + ` FROM schedules
		WHERE next_run_at <= ? AND NOT EXISTS (SELECT 1 FROM firings WHERE schedule_id = schedules.id AND ` + waitingOccurrence + `)
		ORDER BY ` + dueOrder
	var due []schedule.Schedule
	err := s.each(ctx, "list due schedules", query, []any{now.UnixMilli()}, func(row scan) error {
		scheduled, err := scanSchedule(row)
		if err != nil {
			return err
		}
		due = append(due, scheduled)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return due, nil
}

type scan = func(...any) error

func (s *ScheduleStore) each(ctx context.Context, operation, statement string, args []any, visit func(scan) error) error {
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, statement, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := visit(rows.Scan); err != nil {
				return err
			}
		}
		return rows.Err()
	})
	if err != nil {
		return fmt.Errorf("sqlite: %s: %w", operation, err)
	}
	return nil
}

func nullableMillis(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.UnixMilli()
}

func scanSchedule(scan scan) (schedule.Schedule, error) {
	var state schedule.Snapshot
	var provider, model, reasoningEffort string
	var nextRunAt sql.NullInt64
	var createdAt int64
	if err := scan(&state.ID, &state.Title, &state.Instructions, &state.CWD, &state.WorkspaceID, &state.ProjectID,
		&provider, &model, &reasoningEffort, &state.Cron, &state.TimeZone, &nextRunAt, &createdAt, &state.Revision); err != nil {
		return schedule.Schedule{}, err
	}
	if nextRunAt.Valid {
		state.NextRunAt = time.UnixMilli(nextRunAt.Int64)
	}
	state.CreatedAt = time.UnixMilli(createdAt)
	var scheduled schedule.Schedule
	var err error
	if state.ModelSelection, err = flamemodel.NewWithReasoningEffort(provider, model, reasoningEffort); err == nil {
		scheduled, err = schedule.Restore(state)
	}
	if err != nil {
		// A person's edit is refused with the same errors. Here they are a defect.
		return schedule.Schedule{}, fmt.Errorf("restore schedule %q: %v", state.ID, err)
	}
	return scheduled, nil
}

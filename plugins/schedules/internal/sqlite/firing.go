package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/sqljson"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const waitingOccurrence = "capture IS NOT NULL AND due_at IS NOT NULL"

var (
	firingCapture = sqljson.New[schedule.Capture]("capture").OrNull()
	firingRefusal = sqljson.New[protocol.FailureData]("refusal").OrNull()
)

// Firing reads one firing. An occurrence is gone once its schedule was paused
// or deleted.
func (s *ScheduleStore) Firing(ctx context.Context, version string) (firing schedule.Firing, found bool, err error) {
	state := schedule.FiringSnapshot{Version: version}
	var dueAt sql.NullInt64
	var firedAt int64
	var sessionID, runID sql.NullString
	err = s.db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT schedule_id, due_at, fired_at, capture, session_id, run_id, refusal FROM firings WHERE version = ?`, version).
			Scan(&state.ScheduleID, &dueAt, &firedAt, firingCapture.Into(&state.Capture), &sessionID, &runID, firingRefusal.Into(&state.Refusal))
	})
	if errors.Is(err, sql.ErrNoRows) {
		return schedule.Firing{}, false, nil
	}
	if err != nil {
		return schedule.Firing{}, false, fmt.Errorf("sqlite: read firing %q: %w", version, err)
	}
	if dueAt.Valid {
		state.DueAt = time.UnixMilli(dueAt.Int64)
	}
	state.FiredAt = time.UnixMilli(firedAt)
	if runID.Valid {
		state.Run = &schedule.RunReference{SessionID: sessionID.String, RunID: runID.String}
	}
	firing, err = schedule.RestoreFiring(state)
	if err != nil {
		return schedule.Firing{}, false, fmt.Errorf("sqlite: restore firing %q: %v", version, err)
	}
	return firing, true, nil
}

func (s *ScheduleStore) Capture(ctx context.Context, firing schedule.Firing) error {
	state := firing.Snapshot()
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		if _, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO firings(version, schedule_id, due_at, fired_at, capture) VALUES(?,?,?,?,?)`,
			state.Version, state.ScheduleID, nullableMillis(state.DueAt), state.FiredAt.UnixMilli(), firingCapture.Of(state.Capture)); err != nil {
			return fmt.Errorf("sqlite: capture firing %q: %w", state.Version, err)
		}
		return nil
	})
}

// Pending names every firing that has not ended, the oldest first.
func (s *ScheduleStore) Pending(ctx context.Context) ([]string, error) {
	var versions []string
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT version FROM firings WHERE capture IS NOT NULL ORDER BY fired_at, rowid`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var version string
			if err := rows.Scan(&version); err != nil {
				return err
			}
			versions = append(versions, version)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: list pending firings: %w", err)
	}
	return versions, nil
}

// End replaces the capture of a pending firing with what became of it.
func (s *ScheduleStore) End(ctx context.Context, firing schedule.Firing) error {
	state := firing.Snapshot()
	var sessionID, runID any
	if state.Run != nil {
		sessionID, runID = state.Run.SessionID, state.Run.RunID
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE firings SET capture = NULL, session_id = ?, run_id = ?, refusal = ? WHERE version = ? AND capture IS NOT NULL`,
			sessionID, runID, firingRefusal.Of(state.Refusal), state.Version)
		if err != nil {
			return fmt.Errorf("sqlite: end firing %q: %w", state.Version, err)
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return errors.Join(err, fmt.Errorf("sqlite: firing %q was not pending", state.Version))
		}
		return nil
	})
}

// Withdraw removes an occurrence that has not started.
func (s *ScheduleStore) Withdraw(ctx context.Context, scheduleID string) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		if _, err := s.db.Executor(ctx).ExecContext(ctx, `DELETE FROM firings WHERE schedule_id = ? AND `+waitingOccurrence, scheduleID); err != nil {
			return fmt.Errorf("sqlite: withdraw the occurrence of %q: %w", scheduleID, err)
		}
		return nil
	})
}

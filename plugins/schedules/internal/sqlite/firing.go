package sqlite

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const waitingOccurrence = "capture IS NOT NULL AND due_at IS NOT NULL"

// Firing reads one firing. An occurrence is gone once its schedule was paused
// or deleted.
func (s *ScheduleStore) Firing(ctx context.Context, version string) (firing schedule.Firing, found bool, err error) {
	state := schedule.FiringSnapshot{Version: version}
	var dueAt sql.NullInt64
	var firedAt int64
	var capture, sessionID, runID, refusal sql.NullString
	err = s.db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT schedule_id, due_at, fired_at, capture, session_id, run_id, refusal FROM firings WHERE version = ?`, version).
			Scan(&state.ScheduleID, &dueAt, &firedAt, &capture, &sessionID, &runID, &refusal)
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
	if state.Capture, err = decodeStored[schedule.Capture](capture); err == nil {
		state.Refusal, err = decodeStored[protocol.FailureData](refusal)
	}
	if err == nil {
		firing, err = schedule.RestoreFiring(state)
	}
	if err != nil {
		return schedule.Firing{}, false, fmt.Errorf("sqlite: restore firing %q: %w", version, err)
	}
	return firing, true, nil
}

func decodeStored[T any](text sql.NullString) (*T, error) {
	if !text.Valid {
		return nil, nil
	}
	value := new(T)
	return value, json.Unmarshal([]byte(text.String), value, json.RejectUnknownMembers(true))
}

func (s *ScheduleStore) Capture(ctx context.Context, firing schedule.Firing) error {
	state := firing.Snapshot()
	capture, err := json.Marshal(state.Capture)
	if err != nil {
		return err
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		if _, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO firings(version, schedule_id, due_at, fired_at, capture) VALUES(?,?,?,?,?)`,
			state.Version, state.ScheduleID, nullableMillis(state.DueAt), state.FiredAt.UnixMilli(), string(capture)); err != nil {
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
	var sessionID, runID, refusal any
	if state.Run != nil {
		sessionID, runID = state.Run.SessionID, state.Run.RunID
	}
	if state.Refusal != nil {
		encoded, err := json.Marshal(state.Refusal)
		if err != nil {
			return err
		}
		refusal = string(encoded)
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE firings SET capture = NULL, session_id = ?, run_id = ?, refusal = ? WHERE version = ? AND capture IS NOT NULL`,
			sessionID, runID, refusal, state.Version)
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

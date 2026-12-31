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

const (
	ended             = "(run_id IS NOT NULL OR refusal IS NOT NULL)"
	unsettled         = "NOT " + ended
	waitingOccurrence = unsettled + " AND due_at IS NOT NULL"
)

var (
	firingCapture = sqljson.New[schedule.Capture]("capture").OrNull()
	firingRefusal = sqljson.New[protocol.FailureData]("refusal").OrNull()
)

func (s *ScheduleStore) Firing(ctx context.Context, version string) (schedule.Firing, bool, error) {
	return s.firing(ctx, "version = ?", version)
}

func (s *ScheduleStore) Withdrawal(ctx context.Context, command string) (schedule.Firing, bool, error) {
	return s.firing(ctx, "withdrawn_by = ?", command)
}

func (s *ScheduleStore) firing(ctx context.Context, where, key string) (firing schedule.Firing, found bool, err error) {
	var state schedule.FiringSnapshot
	var dueAt sql.NullInt64
	var firedAt int64
	var sessionID, runID sql.NullString
	err = s.db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT version, schedule_id, due_at, fired_at, capture,
			coalesce(withdrawn_by, ''), session_id, run_id, refusal FROM firings WHERE `+where, key).
			Scan(&state.Version, &state.ScheduleID, &dueAt, &firedAt, firingCapture.Into(&state.Capture), &state.WithdrawnBy, &sessionID, &runID, firingRefusal.Into(&state.Refusal))
	})
	if errors.Is(err, sql.ErrNoRows) {
		return schedule.Firing{}, false, nil
	}
	if err != nil {
		return schedule.Firing{}, false, fmt.Errorf("sqlite: read firing: %w", err)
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
		return schedule.Firing{}, false, fmt.Errorf("sqlite: restore firing %q: %v", state.Version, err)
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
	const query = "SELECT version FROM firings WHERE " + unsettled + " ORDER BY seq"
	err := s.each(ctx, "list pending firings", query, nil, func(row scan) error {
		var version string
		if err := row(&version); err != nil {
			return err
		}
		versions = append(versions, version)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return versions, nil
}

// A confirmed start settles either a pending capture or its withdrawal.
// A refusal can only settle a capture, never a concurrent withdrawal.
func (s *ScheduleStore) End(ctx context.Context, firing schedule.Firing) error {
	state := firing.Snapshot()
	var sessionID, runID any
	if state.Run != nil {
		sessionID, runID = state.Run.SessionID, state.Run.RunID
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE firings
			SET capture = NULL, withdrawn_by = NULL, session_id = ?, run_id = ?, refusal = ?
			WHERE version = ? AND (capture IS NOT NULL OR (withdrawn_by IS NOT NULL AND ?))`,
			sessionID, runID, firingRefusal.Of(state.Refusal), state.Version, state.Run != nil)
		if err != nil {
			return fmt.Errorf("sqlite: end firing %q: %w", state.Version, err)
		}
		// Only an automatic opening can race a withdrawal.
		if changed, err := result.RowsAffected(); err != nil || (firing.Requested() && changed != 1) {
			return errors.Join(err, fmt.Errorf("sqlite: firing %q was not pending", state.Version))
		}
		return nil
	})
}

// Withdraw consumes the right to start the occurrence in the same transaction
// as the edit, before sending anything to Runtime.
func (s *ScheduleStore) Withdraw(ctx context.Context, scheduleID, command string) error {
	_, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE firings SET capture = NULL, withdrawn_by = ?
		WHERE schedule_id = ? AND `+waitingOccurrence+` AND capture IS NOT NULL`, command, scheduleID)
	if err != nil {
		return fmt.Errorf("sqlite: withdraw the occurrence of %q: %w", scheduleID, err)
	}
	return nil
}

// Retire drops an occurrence only once Runtime has fenced its original key.
func (s *ScheduleStore) Retire(ctx context.Context, version string) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		if _, err := s.db.Executor(ctx).ExecContext(ctx, "DELETE FROM firings WHERE version = ? AND withdrawn_by IS NOT NULL", version); err != nil {
			return fmt.Errorf("sqlite: retire firing %q: %w", version, err)
		}
		return nil
	})
}

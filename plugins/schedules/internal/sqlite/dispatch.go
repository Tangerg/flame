package sqlite

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
)

func (s *ScheduleStore) AcceptRun(ctx context.Context, request schedule.RunRequest) error {
	table := "schedule_firings"
	if _, manual := request.(schedule.ManualRun); manual {
		table = "manual_firings"
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		connection := s.db.Executor(ctx)
		var state string
		err := connection.QueryRowContext(ctx, `SELECT state FROM `+table+` WHERE run_id = ?`, request.RunID()).Scan(&state)
		if err != nil {
			return fmt.Errorf("sqlite: load captured firing %q: %w", request.RunID(), err)
		}
		switch state {
		case firingAccepted:
			return nil
		case firingPending:
		default:
			return fmt.Errorf("sqlite: cannot accept captured firing %q in state %s", request.RunID(), state)
		}
		if _, err := connection.ExecContext(ctx, `UPDATE `+table+` SET state = ? WHERE run_id = ?`, firingAccepted, request.RunID()); err != nil {
			return fmt.Errorf("sqlite: accept captured firing %q: %w", request.RunID(), err)
		}
		return s.recordAcceptedRun(ctx, request.ScheduleID(), request.FiredAt())
	})
}

func (s *ScheduleStore) RefuseOccurrence(ctx context.Context, occurrence schedule.Occurrence, reason string) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		updated, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE schedule_firings SET state = ?, refusal = ? WHERE run_id = ? AND state = ?`,
			firingRefused, reason, occurrence.RunID(), firingPending)
		if err != nil {
			return fmt.Errorf("sqlite: refuse captured occurrence %q: %w", occurrence.RunID(), err)
		}
		rows, err := updated.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect refusal for captured occurrence %q: %w", occurrence.RunID(), err)
		}
		if rows != 1 {
			return fmt.Errorf("sqlite: captured occurrence %q is no longer pending", occurrence.RunID())
		}
		return nil
	})
}

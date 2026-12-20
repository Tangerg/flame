package sqlite

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
)

func (s *ScheduleStore) AcceptOccurrence(ctx context.Context, request schedule.Occurrence, ref schedule.RunReference) error {
	if err := ref.Validate(); err != nil {
		return err
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		connection := s.db.Executor(ctx)
		var state string
		var prior schedule.RunReference
		err := connection.QueryRowContext(ctx, `SELECT state,coalesce(session_id,''),coalesce(run_id,'') FROM schedule_firings WHERE schedule_id=? AND due_at=?`, request.ScheduleID(), request.Key().DueAt().UnixMilli()).Scan(&state, &prior.SessionID, &prior.RunID)
		if err != nil {
			return fmt.Errorf("sqlite: load captured firing %q: %w", request.EventVersion(), err)
		}
		switch state {
		case firingAccepted:
			if prior != ref {
				return fmt.Errorf("sqlite: inconsistent acceptance for %q", request.EventVersion())
			}
			return nil
		case firingPending:
		default:
			return fmt.Errorf("sqlite: cannot accept captured firing %q in state %s", request.EventVersion(), state)
		}
		if _, err := connection.ExecContext(ctx, `UPDATE schedule_firings SET state=?,session_id=?,run_id=? WHERE schedule_id=? AND due_at=?`, firingAccepted, ref.SessionID, ref.RunID, request.ScheduleID(), request.Key().DueAt().UnixMilli()); err != nil {
			return fmt.Errorf("sqlite: accept captured firing %q: %w", request.EventVersion(), err)
		}
		return s.recordAcceptedRun(ctx, request, ref)
	})
}

func (s *ScheduleStore) RefuseOccurrence(ctx context.Context, occurrence schedule.Occurrence, reason string) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		updated, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE schedule_firings SET state = ?, refusal = ? WHERE schedule_id=? AND due_at=? AND state=?`,
			firingRefused, reason, occurrence.ScheduleID(), occurrence.Key().DueAt().UnixMilli(), firingPending)
		if err != nil {
			return fmt.Errorf("sqlite: refuse captured occurrence %q: %w", occurrence.EventVersion(), err)
		}
		rows, err := updated.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect refusal for captured occurrence %q: %w", occurrence.EventVersion(), err)
		}
		if rows != 1 {
			return fmt.Errorf("sqlite: captured occurrence %q is no longer pending", occurrence.EventVersion())
		}
		return nil
	})
}

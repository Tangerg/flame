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
		var accepted bool
		err := connection.QueryRowContext(ctx, `SELECT state = ? FROM `+table+` WHERE run_id = ?`, firingAccepted, request.RunID()).Scan(&accepted)
		if err != nil {
			return fmt.Errorf("sqlite: load captured firing %q: %w", request.RunID(), err)
		}
		if accepted {
			return nil
		}
		if _, err := connection.ExecContext(ctx, `UPDATE `+table+` SET state = ? WHERE run_id = ?`, firingAccepted, request.RunID()); err != nil {
			return fmt.Errorf("sqlite: accept captured firing %q: %w", request.RunID(), err)
		}
		return s.recordAcceptedRun(ctx, request.ScheduleID(), request.FiredAt())
	})
}

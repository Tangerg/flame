package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
)

func (s *ScheduleStore) CapturedRun(ctx context.Context, id identity.RunID) (schedule.RunRequest, error) {
	var result schedule.RunRequest
	err := s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		occurrence, err := scanOccurrence(s.db.Executor(ctx).QueryRowContext(ctx,
			`SELECT `+occurrenceColumns+` FROM schedule_firings WHERE run_id = ?`, id).Scan)
		if err == nil {
			result = occurrence.RunRequest()
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("sqlite: read captured schedule occurrence for Run %q: %w", id, err)
		}
		var encoded string
		if err := s.db.Executor(ctx).QueryRowContext(ctx, `SELECT captured_request_json FROM manual_firings WHERE run_id=?`, id).Scan(&encoded); err != nil {
			return err
		}
		var scopeErr error
		result, scopeErr = restoreManual(id, encoded)
		return scopeErr
	})
	return result, err
}

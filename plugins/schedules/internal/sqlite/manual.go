package sqlite

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/identity"
)

const (
	manualScheduleID  = `json_extract(captured_request_json, '$.scheduleId')`
	manualFiredMillis = `CAST(ROUND(unixepoch(json_extract(captured_request_json, '$.firedAt'), 'subsec') * 1000) AS INTEGER)`
)

var manualSchema = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS manual_firings (
	run_id TEXT PRIMARY KEY,
	`+runtimeTargetReference+`,
	captured_request_json TEXT NOT NULL CHECK(json_valid(captured_request_json))
		CHECK(json_type(captured_request_json,'$.commandId') IS 'text' AND length(json_extract(captured_request_json,'$.commandId')) > 0)
		CHECK(json_type(captured_request_json,'$.firedAt') IS 'text'),
	state TEXT NOT NULL CHECK(state IN ('%s','%s'))
)`, firingPending, firingAccepted)

func (s *ScheduleStore) QueueManual(ctx context.Context, request schedule.ManualRun) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		encoded, err := json.Marshal(request.Snapshot())
		if err != nil {
			return err
		}
		_, err = s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO manual_firings(run_id,captured_request_json,state) VALUES(?,?,?)`, request.RunID(), string(encoded), firingPending)
		return err
	})
}

func (s *ScheduleStore) PendingManual(ctx context.Context, afterID identity.RunID, limit int) ([]schedule.ManualRun, error) {
	var result []schedule.ManualRun
	err := s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		if limit <= 0 || limit > schedule.MaximumDispatchBatch {
			return errors.New("schedule: invalid manual dispatch limit")
		}
		rows, err := s.db.Executor(ctx).QueryContext(ctx, `SELECT run_id,captured_request_json FROM manual_firings WHERE `+pendingFiring+` AND run_id>? ORDER BY run_id LIMIT ?`, afterID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id identity.RunID
			var encoded string
			if err := rows.Scan(&id, &encoded); err != nil {
				return err
			}
			request, err := restoreManual(id, encoded)
			if err != nil {
				return err
			}
			result = append(result, request)
		}
		return rows.Err()
	})
	return result, err
}

func (s *ScheduleStore) CapturedManual(ctx context.Context, id identity.RunID) (schedule.ManualRun, error) {
	var encoded string
	if err := s.db.Executor(ctx).QueryRowContext(ctx, `SELECT captured_request_json FROM manual_firings WHERE run_id=?`, id).Scan(&encoded); err != nil {
		return schedule.ManualRun{}, fmt.Errorf("sqlite: load captured manual Run %q: %w", id, err)
	}
	return restoreManual(id, encoded)
}

func restoreManual(id identity.RunID, encoded string) (schedule.ManualRun, error) {
	var snapshot schedule.ManualSnapshot
	if err := json.Unmarshal([]byte(encoded), &snapshot, json.RejectUnknownMembers(true)); err != nil {
		return schedule.ManualRun{}, err
	}
	return schedule.RestoreManual(id, snapshot)
}

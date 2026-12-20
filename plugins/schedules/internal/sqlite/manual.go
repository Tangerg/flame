package sqlite

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
)

const manualSchema = `CREATE TABLE IF NOT EXISTS manual_firings (
	` + runtimeTargetReference + `,
	captured_request_json TEXT NOT NULL CHECK(json_valid(captured_request_json))
		CHECK(json_type(captured_request_json,'$.commandId') IS 'text' AND length(json_extract(captured_request_json,'$.commandId')) > 0)
		CHECK(json_type(captured_request_json,'$.firedAt') IS 'text'),
	command_id TEXT GENERATED ALWAYS AS (json_extract(captured_request_json,'$.commandId')) VIRTUAL
		NOT NULL UNIQUE REFERENCES commands(id)
)`

func (s *ScheduleStore) QueueManual(ctx context.Context, request schedule.ManualRun) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		encoded, err := json.Marshal(request.Snapshot())
		if err != nil {
			return err
		}
		_, err = s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO manual_firings(captured_request_json) VALUES(?)`, string(encoded))
		return err
	})
}

// Only the transaction that first settles the original command may advance the catalog.
func (s *ScheduleStore) AcceptManual(ctx context.Context, request schedule.ManualRun, ref schedule.RunReference, command *pluginstorage.Admission[schedule.RunReference]) error {
	if !command.BelongsTo(s.db, wire.RunNow, request.CommandID()) {
		return errors.New("schedule: manual firing belongs to a different command")
	}
	if err := ref.Validate(); err != nil {
		return err
	}
	reply, err := pluginsdk.EncodeReply(ref, nil, nil)
	if err != nil {
		return err
	}
	return command.SettleExternal(ctx, reply, func(ctx context.Context) error {
		return s.recordAcceptedRun(ctx, request, ref)
	})
}

func (s *ScheduleStore) PendingManual(ctx context.Context, afterCommandID string, limit int) ([]schedule.ManualRun, error) {
	var result []schedule.ManualRun
	err := s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		if limit <= 0 || limit > schedule.MaximumDispatchBatch {
			return errors.New("schedule: invalid manual dispatch limit")
		}
		rows, err := s.db.Executor(ctx).QueryContext(ctx, `SELECT f.captured_request_json
			FROM commands c JOIN manual_firings f ON f.command_id = c.id
			WHERE c.reply IS NULL AND c.id > ? ORDER BY c.id LIMIT ?`, afterCommandID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var encoded string
			if err := rows.Scan(&encoded); err != nil {
				return err
			}
			request, err := restoreManual(encoded)
			if err != nil {
				return err
			}
			result = append(result, request)
		}
		return rows.Err()
	})
	return result, err
}

func (s *ScheduleStore) CapturedManual(ctx context.Context, id string) (schedule.ManualRun, error) {
	var encoded string
	if err := s.db.Executor(ctx).QueryRowContext(ctx, `SELECT captured_request_json FROM manual_firings WHERE command_id=?`, id).Scan(&encoded); err != nil {
		return schedule.ManualRun{}, fmt.Errorf("sqlite: load captured manual Run %q: %w", id, err)
	}
	return restoreManual(encoded)
}

func restoreManual(encoded string) (schedule.ManualRun, error) {
	var snapshot schedule.ManualSnapshot
	if err := json.Unmarshal([]byte(encoded), &snapshot, json.RejectUnknownMembers(true)); err != nil {
		return schedule.ManualRun{}, err
	}
	return schedule.RestoreManual(snapshot)
}

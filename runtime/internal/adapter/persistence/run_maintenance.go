package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// OweMaintenance joins the transaction that completes a root Run, so the work
// after it is due from the moment the Run is known to have completed.
func (r *RunStore) OweMaintenance(ctx context.Context, runID identity.RunID) error {
	return r.db.write(ctx, func(ctx context.Context) error {
		if _, err := r.db.connection(ctx).ExecContext(ctx, `INSERT INTO run_maintenance (run_id) VALUES (?)`, runID); err != nil {
			return fmt.Errorf("sqlite: owe maintenance for Run %q: %w", runID, err)
		}
		return nil
	})
}

// DueMaintenance finds the Run that completed first among those whose
// maintenance is still due.
func (r *RunStore) DueMaintenance(ctx context.Context) (rundomain.CompletedWork, bool, error) {
	return scopedPair(ctx, r.db.read, func(ctx context.Context) (rundomain.CompletedWork, bool, error) {
		var work rundomain.CompletedWork
		var finished int64
		err := r.db.connection(ctx).QueryRowContext(ctx, `
		SELECT root.run_id, root.session_id, root.finished_at, (
		    SELECT COUNT(DISTINCT attempt.call_id)
		      FROM tool_invocations AS attempt
		     WHERE attempt.session_id = root.session_id AND attempt.state = ?
		       AND attempt.run_id IN (
		           SELECT member.run_id FROM runs AS member
		            WHERE member.session_id = root.session_id
		              AND (member.run_id = root.run_id OR member.root_run_id = root.run_id)
		       )
		), EXISTS (
		    SELECT 1 FROM history_items AS item
		     WHERE item.session_id = root.session_id AND item.run_id = root.run_id
		       AND json_extract(item.payload, '$.kind') = ?
		)
		FROM run_maintenance AS due JOIN runs AS root USING (run_id)
		ORDER BY root.finished_at, root.run_id LIMIT 1`,
			string(runs.ToolInvocationCompleted), string(transcript.Compaction),
		).Scan(&work.RunID, &work.SessionID, &finished, &work.ToolCalls, &work.Compacted)
		if errors.Is(err, sql.ErrNoRows) {
			return rundomain.CompletedWork{}, false, nil
		}
		if err != nil {
			return rundomain.CompletedWork{}, false, fmt.Errorf("sqlite: read due Run maintenance: %w", err)
		}
		work.FinishedAt = time.Unix(0, finished).UTC()
		return work, true, nil
	})
}

// SettleMaintenance finds nothing to settle once the Session was deleted.
func (r *RunStore) SettleMaintenance(ctx context.Context, runID identity.RunID) error {
	return r.db.write(ctx, func(ctx context.Context) error {
		if _, err := r.db.connection(ctx).ExecContext(ctx, `DELETE FROM run_maintenance WHERE run_id = ?`, runID); err != nil {
			return fmt.Errorf("sqlite: settle maintenance for Run %q: %w", runID, err)
		}
		return nil
	})
}

package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

func (r *RunStore) ListNonTerminalRuns(ctx context.Context) ([]run.Run, error) {
	return r.listNonTerminalRuns(ctx, "")
}

// Both resume and subtree cancellation retain the accepted transition here
// until the original execution has taken ownership again.
const withoutAcceptedContinuation = ` AND NOT EXISTS (
	SELECT 1 FROM accepted_continuations AS accepted
	WHERE accepted.root_run_id = COALESCE(NULLIF(r.root_run_id, ''), r.run_id)
)`

func (r *RunStore) listNonTerminalRuns(ctx context.Context, restriction string) ([]run.Run, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]run.Run, error) {
		rows, err := r.db.connection(ctx).QueryContext(ctx, `SELECT `+runColumns+`
		   FROM runs AS r
		   `+runReadJoins+`
		  WHERE r.state != ?`+restriction+`
		  ORDER BY r.created_at, r.run_id`, string(run.Finished))
		if err != nil {
			return nil, fmt.Errorf("sqlite: list non-terminal Runs: %w", err)
		}
		defer rows.Close()
		var runs []run.Run
		for rows.Next() {
			run, err := scanRunForRecovery(rows)
			if err != nil {
				return nil, fmt.Errorf("sqlite: list non-terminal Runs: %w", err)
			}
			runs = append(runs, run)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: list non-terminal Runs: %w", err)
		}
		return runs, nil
	})
}

package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

// Both resume and subtree cancellation retain the accepted transition here
// until the original execution has taken ownership again.
const withoutAcceptedContinuation = ` AND NOT EXISTS (
	SELECT 1 FROM accepted_continuations AS accepted
	WHERE accepted.root_run_id = COALESCE(NULLIF(r.root_run_id, ''), r.run_id)
)`

func (s *RecoveryStore) ListRecoveryCandidates(ctx context.Context) ([]run.Run, error) {
	db := s.runs.db
	return scopedValue(ctx, db.read, func(ctx context.Context) ([]run.Run, error) {
		rows, err := db.connection(ctx).QueryContext(ctx, `SELECT `+runColumns+`
		   FROM runs AS r
		   `+runReadJoins+`
		  WHERE r.`+nonTerminalRunPredicate+withoutAcceptedContinuation+`
		  ORDER BY r.created_at, r.run_id`)
		if err != nil {
			return nil, fmt.Errorf("persistence: list non-terminal runs: %w", err)
		}
		defer rows.Close()
		var runs []run.Run
		for rows.Next() {
			scanned, err := scanRunForRecovery(rows)
			if err != nil {
				return nil, fmt.Errorf("persistence: list non-terminal runs: %w", err)
			}
			runs = append(runs, scanned)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("persistence: list non-terminal runs: %w", err)
		}
		return runs, nil
	})
}

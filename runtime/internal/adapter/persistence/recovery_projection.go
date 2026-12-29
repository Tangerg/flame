package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// Resume and subtree cancellation own their accepted transition until the
// original execution takes it back. Recheck that exclusion after admission.
const unacceptedRoot = ` AND run_id NOT IN (SELECT root_run_id FROM accepted_continuations)`

func (s *RecoveryStore) ListRecoveryCandidates(ctx context.Context) ([]runs.RecoveryCandidate, error) {
	db := s.runs.db
	return scopedValue(ctx, db.read, func(ctx context.Context) ([]runs.RecoveryCandidate, error) {
		var candidates []runs.RecoveryCandidate
		err := db.eachRow(ctx, activeRoots+unacceptedRoot+` ORDER BY session_id`, nil, func(row scanRow) error {
			var candidate runs.RecoveryCandidate
			if err := row.Scan(&candidate.SessionID, &candidate.ID, &candidate.SegmentID); err != nil {
				return err
			}
			candidates = append(candidates, candidate)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("persistence: list recovery candidates: %w", err)
		}
		return candidates, nil
	})
}

func (s *RecoveryStore) RecoveryTree(ctx context.Context, rootID identity.RunID) ([]run.Run, error) {
	const target = `SELECT run_id AS tree_root_id FROM runs WHERE run_id = ? AND ` + activeRootRunPredicate + unacceptedRoot
	return s.runs.readTree(ctx, rootID, target, allowMissingPendingSet)
}

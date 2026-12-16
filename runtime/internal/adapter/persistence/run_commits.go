package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
)

func (r *RunStore) RecordRunCommit(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, segmentID identity.SegmentID, commitID runs.CommitID) error {
	return r.db.write(ctx, func(ctx context.Context) error {
		if err := validateRunCommitIdentity(sessionID, runID, segmentID, commitID); err != nil {
			return err
		}
		result, err := r.db.connection(ctx).ExecContext(ctx, `UPDATE runs SET commit_segment_id = ?, commit_id = ?
		  WHERE session_id = ? AND run_id = ? AND state = ? AND active_segment_id = ?`, segmentID, commitID.String(), sessionID, runID, string(rundomain.Running), segmentID)
		if err != nil {
			return fmt.Errorf("sqlite: record Run commit %q: %w", commitID, err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect Run commit %q marker: %w", commitID, err)
		}
		if changed != 1 {
			return fmt.Errorf("sqlite: Run commit %q lost its active-segment fence", commitID)
		}
		return nil
	})
}

func (r *RunStore) RecordWaitingRunCommit(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, commitID runs.CommitID) error {
	return r.db.write(ctx, func(ctx context.Context) error {
		if err := validateWaitingRunCommitIdentity(sessionID, runID, commitID); err != nil {
			return err
		}
		result, err := r.db.connection(ctx).ExecContext(ctx, `UPDATE runs SET commit_segment_id = '', commit_id = ?
		  WHERE session_id = ? AND run_id = ? AND state = ? AND active_segment_id = ''`, commitID.String(), sessionID, runID, string(rundomain.Waiting))
		if err != nil {
			return fmt.Errorf("sqlite: record waiting Run commit %q: %w", commitID, err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect waiting Run commit %q marker: %w", commitID, err)
		}
		if changed != 1 {
			return fmt.Errorf("sqlite: waiting Run commit %q lost its state fence", commitID)
		}
		return nil
	})
}

type runCommitMarker struct {
	segmentID identity.SegmentID
	commitID  runs.CommitID
}

func newRunCommitMarker(sessionID identity.SessionID, runID identity.RunID, segmentID identity.SegmentID, commitID runs.CommitID) (*runCommitMarker, error) {
	if err := validateRunCommitIdentity(sessionID, runID, segmentID, commitID); err != nil {
		return nil, err
	}
	return &runCommitMarker{segmentID: segmentID, commitID: commitID}, nil
}

func (r *runCommitMarker) databaseValues() (string, string) {
	if r == nil {
		return "", ""
	}
	return r.segmentID.String(), r.commitID.String()
}

func (r *RunStore) RunCommitCommitted(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, segmentID identity.SegmentID, commitID runs.CommitID) (bool, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (bool, error) {
		if segmentID.IsZero() {
			if err := validateWaitingRunCommitIdentity(sessionID, runID, commitID); err != nil {
				return false, err
			}
		} else if err := validateRunCommitIdentity(sessionID, runID, segmentID, commitID); err != nil {
			return false, err
		}
		var found int
		err := r.db.connection(ctx).QueryRowContext(ctx, `SELECT count(*)
		   FROM runs
		  WHERE session_id = ? AND run_id = ?
		    AND commit_segment_id = ? AND commit_id = ?
		    AND ((state = ? AND active_segment_id = ?) OR state IN (?, ?))`, sessionID, runID, segmentID, commitID.String(), string(rundomain.Running), segmentID, string(rundomain.Waiting), string(rundomain.Finished)).Scan(&found)
		if err != nil {
			return false, fmt.Errorf("sqlite: verify Run commit %q: %w", commitID, err)
		}
		return found == 1, nil
	})
}

func validateRunCommitIdentity(sessionID identity.SessionID, runID identity.RunID, segmentID identity.SegmentID, commitID runs.CommitID) error {
	if err := validateRunCoordinates("verify Run commit", sessionID, runID, segmentID); err != nil {
		return err
	}
	if err := commitID.Validate(); err != nil {
		return fmt.Errorf("sqlite: verify Run commit: %w", err)
	}
	return nil
}

func validateRunCoordinates(operation string, sessionID identity.SessionID, runID identity.RunID, segmentID identity.SegmentID) error {
	if err := validateResource(operation, sessionID); err != nil {
		return err
	}
	if err := validateResource(operation, runID); err != nil {
		return err
	}
	if err := segmentID.Validate(); err != nil {
		return fmt.Errorf("sqlite: %s: %w", operation, err)
	}
	return nil
}

func validateWaitingRunCommitIdentity(sessionID identity.SessionID, runID identity.RunID, commitID runs.CommitID) error {
	if err := validateResource("verify waiting Run commit", sessionID); err != nil {
		return err
	}
	if err := validateResource("verify waiting Run commit", runID); err != nil {
		return err
	}
	if err := commitID.Validate(); err != nil {
		return fmt.Errorf("sqlite: verify waiting Run commit: %w", err)
	}
	return nil
}

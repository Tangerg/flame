package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

type resultOwner struct {
	runID     identity.RunID
	segmentID identity.SegmentID
}

func (db *database) resultOwner(ctx context.Context, sessionID identity.SessionID, receipt runs.ResultReceipt) (*resultOwner, error) {
	var owner resultOwner
	var session identity.SessionID
	var digest string
	err := db.connection(ctx).QueryRowContext(ctx, `SELECT session_id, run_id, segment_id, result_digest
		FROM tool_invocations WHERE call_id = ? AND result_digest IS NOT NULL`, receipt.CallID).
		Scan(&session, &owner.runID, &owner.segmentID, &digest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: read Tool publication: %w", err)
	}
	if session != sessionID || digest != receipt.Digest.String() {
		return nil, errors.New("sqlite: Tool publication belongs to another Session or content")
	}
	return &owner, nil
}

// A retained execution tree can outlive the Segment that produced a result.
func (s *ExecutorCheckpointStore) ExecutionResultCommitted(ctx context.Context, sessionID identity.SessionID, receipt runs.ResultReceipt) (bool, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (bool, error) {
		owner, err := s.db.resultOwner(ctx, sessionID, receipt)
		return owner != nil, err
	})
}

func (r *RunStore) ResultPublicationCommitted(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, segmentID identity.SegmentID, receipt runs.ResultReceipt) (bool, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (bool, error) {
		if err := r.RequireActiveSegment(ctx, sessionID, runID, segmentID); err != nil {
			return false, err
		}
		owner, err := r.db.resultOwner(ctx, sessionID, receipt)
		if err != nil || owner == nil {
			return false, err
		}
		if owner.runID != runID || owner.segmentID != segmentID {
			return false, errors.New("sqlite: Tool publication belongs to another Run or Segment")
		}
		return true, nil
	})
}

func (r *RunStore) UnpublishedToolResults(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) ([]chat.ToolResult, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]chat.ToolResult, error) {
		rows, err := r.db.connection(ctx).QueryContext(ctx, `SELECT model_result FROM tool_invocations
			WHERE session_id = ?1 AND run_id = ?2 AND source_message_seq = (SELECT max(seq) FROM messages WHERE session_id = ?1)
			ORDER BY call_id`, sessionID, runID)
		if err != nil {
			return nil, fmt.Errorf("sqlite: read unpublished Tool results: %w", err)
		}
		defer rows.Close()
		var results []chat.ToolResult
		for rows.Next() {
			var encoded []byte
			if err := rows.Scan(&encoded); err != nil {
				return nil, fmt.Errorf("sqlite: scan unpublished Tool result: %w", err)
			}
			var result chat.ToolResult
			if err := decodeStoredJSON(encoded, &result); err != nil {
				return nil, fmt.Errorf("sqlite: decode unpublished Tool result: %w", err)
			}
			if err := result.Validate(); err != nil {
				return nil, fmt.Errorf("sqlite: stored unpublished Tool result: %w", err)
			}
			results = append(results, result)
		}
		return results, rows.Err()
	})
}

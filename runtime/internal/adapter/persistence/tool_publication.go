package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

// modelResult is empty while a Tool call has given the model no result.
var modelResult = sqljson.New[chat.ToolResult]("model_result")

type toolPublication struct {
	runID     identity.RunID
	segmentID identity.SegmentID
	digest    scoperun.Digest
}

func (db *database) toolPublication(ctx context.Context, sessionID identity.SessionID, callID string) (toolPublication, bool, error) {
	var publication toolPublication
	var digest string
	err := db.connection(ctx).QueryRowContext(ctx, `SELECT run_id, segment_id, result_digest
		FROM tool_invocations WHERE session_id = ? AND call_id = ? AND result_digest IS NOT NULL`, sessionID, callID).
		Scan(&publication.runID, &publication.segmentID, &digest)
	if errors.Is(err, sql.ErrNoRows) {
		return toolPublication{}, false, nil
	}
	if err == nil {
		publication.digest, err = scoperun.ParseDigest(digest)
	}
	if err != nil {
		return toolPublication{}, false, fmt.Errorf("persistence: read tool publication: %w", err)
	}
	return publication, true, nil
}

// A retained execution tree can outlive the Segment that produced a result.
func (s *ExecutorCheckpointStore) PublishedResult(ctx context.Context, sessionID identity.SessionID, callID string) (scoperun.Digest, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (scoperun.Digest, bool, error) {
		publication, found, err := s.db.toolPublication(ctx, sessionID, callID)
		return publication.digest, found, err
	})
}

func (r *RunStore) ResultPublicationCommitted(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, segmentID identity.SegmentID, receipt runs.ResultReceipt) (bool, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (bool, error) {
		if err := r.RequireActiveSegment(ctx, sessionID, runID, segmentID); err != nil {
			return false, err
		}
		publication, found, err := r.db.toolPublication(ctx, sessionID, receipt.CallID)
		if err != nil || !found {
			return false, err
		}
		if publication != (toolPublication{runID: runID, segmentID: segmentID, digest: receipt.Digest}) {
			return false, errors.New("persistence: tool publication belongs to another run, segment or content")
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
			return nil, fmt.Errorf("persistence: read unpublished tool results: %w", err)
		}
		defer rows.Close()
		var results []chat.ToolResult
		for rows.Next() {
			var result chat.ToolResult
			if err := rows.Scan(modelResult.Into(&result)); err != nil {
				return nil, fmt.Errorf("persistence: read unpublished tool result: %w", err)
			}
			if err := result.Validate(); err != nil {
				return nil, fmt.Errorf("persistence: stored unpublished tool result: %w", err)
			}
			results = append(results, result)
		}
		return results, rows.Err()
	})
}

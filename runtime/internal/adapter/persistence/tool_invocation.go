package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/instant"
)

type ToolInvocationStore struct{ db *database }

func newToolInvocationStore(db *database) *ToolInvocationStore {
	return &ToolInvocationStore{db: db}
}

func (t *ToolInvocationStore) ListOpenToolInvocations(ctx context.Context) ([]runs.OpenToolInvocation, error) {
	return scopedValue(ctx, t.db.read, func(ctx context.Context) ([]runs.OpenToolInvocation, error) {
		rows, err := t.db.connection(ctx).QueryContext(ctx, `
		SELECT session_id, run_id, segment_id, call_id, source_call_id, effect, item_id, started_at
		  FROM tool_invocations
		 WHERE state = ?
		 ORDER BY session_id, run_id, segment_id, call_id, item_id
	`, string(runs.ToolInvocationStarted))
		if err != nil {
			return nil, fmt.Errorf("sqlite: list started Tool invocations: %w", err)
		}
		defer rows.Close()
		var open []runs.OpenToolInvocation
		for rows.Next() {
			var invocation runs.OpenToolInvocation
			var startedAt int64
			if err := rows.Scan(&invocation.SessionID, &invocation.RunID, &invocation.SegmentID, &invocation.CallID, &invocation.SourceCallID, &invocation.Effect, &invocation.ItemID, &startedAt); err != nil {
				return nil, fmt.Errorf("sqlite: scan started Tool invocation: %w", err)
			}
			invocation.StartedAt = time.Unix(0, startedAt).UTC()
			if err := invocation.Validate(); err != nil {
				return nil, fmt.Errorf("sqlite: restore started Tool invocation: %w", err)
			}
			open = append(open, invocation)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: iterate started Tool invocations: %w", err)
		}
		return open, nil
	})
}

func (t *ToolInvocationStore) RecordToolInvocation(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, invocation runs.ToolInvocationCommit) error {
	if err := invocation.Validate(); err != nil {
		return err
	}
	if err := validateRunCoordinates("Tool invocation", sessionID, runID, invocation.SegmentID); err != nil {
		return err
	}
	switch invocation.State {
	case runs.ToolInvocationStarted:
		return t.start(ctx, sessionID, runID, invocation)
	case runs.ToolInvocationCompleted:
		return t.complete(ctx, sessionID, runID, invocation)
	case runs.ToolInvocationRefused:
		return t.refuse(ctx, sessionID, runID, invocation)
	default:
		return t.finish(ctx, sessionID, runID, invocation)
	}
}

func (t *ToolInvocationStore) start(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, invocation runs.ToolInvocationCommit) error {
	if err := instant.Validate(invocation.StartedAt); err != nil {
		return fmt.Errorf("sqlite: Tool invocation start time: %w", err)
	}
	return t.db.write(ctx, func(ctx context.Context) error {
		if invocation.Caller != nil {
			if err := t.retainCaller(ctx, *invocation.Caller); err != nil {
				return err
			}
		}
		result, err := t.db.connection(ctx).ExecContext(ctx, `INSERT INTO tool_invocations(
		   call_id, source_call_id, effect, item_id, session_id, run_id, segment_id, state, started_at, finished_at)
		 SELECT ?, ?, ?, ?, session_id, run_id, ?, ?, ?, NULL
		   FROM runs
		  WHERE run_id = ? AND session_id = ? AND state = ? AND active_segment_id = ?`, invocation.CallID, invocation.SourceCallID, invocation.Effect, invocation.ItemID, invocation.SegmentID, string(runs.ToolInvocationStarted), invocation.StartedAt.UTC().UnixNano(), runID, sessionID, string(rundomain.Running), invocation.SegmentID)
		if err != nil {
			return fmt.Errorf("sqlite: start Tool invocation %q: %w", invocation.CallID, err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect Tool invocation %q start: %w", invocation.CallID, err)
		}
		if changed != 1 {
			return fmt.Errorf("sqlite: Tool invocation %q has no owning active Run", invocation.CallID)
		}
		return nil
	})
}

func (t *ToolInvocationStore) complete(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, invocation runs.ToolInvocationCommit) error {
	return t.db.write(ctx, func(ctx context.Context) error {
		if err := instant.Validate(invocation.StartedAt, invocation.FinishedAt); err != nil {
			return fmt.Errorf("sqlite: Tool invocation times: %w", err)
		}
		publication := invocation.Publication
		encoded, err := encodeStoredJSON(publication.ModelResult)
		if err != nil {
			return fmt.Errorf("sqlite: encode exact Tool result: %w", err)
		}
		result, err := t.db.connection(ctx).ExecContext(ctx, `
		UPDATE tool_invocations
		   SET state = ?, finished_at = ?, result_digest = ?, model_result = ?, source_message_seq = `+answeredMessageSQL+`
		  FROM runs
		 WHERE `+owningRunSQL+` AND runs.run_id = tool_invocations.run_id AND runs.session_id = tool_invocations.session_id
		   AND tool_invocations.segment_id = runs.active_segment_id
		   AND tool_invocations.call_id = ? AND tool_invocations.source_call_id = ? AND tool_invocations.effect = ?
		   AND tool_invocations.item_id = ? AND tool_invocations.state = ? AND tool_invocations.started_at = ?`,
			string(invocation.State), invocation.FinishedAt.UTC().UnixNano(), publication.Digest.String(), string(encoded),
			sessionID, runID, string(rundomain.Running), invocation.SegmentID,
			invocation.CallID, invocation.SourceCallID, invocation.Effect,
			invocation.ItemID, string(runs.ToolInvocationStarted), invocation.StartedAt.UTC().UnixNano())
		if err != nil {
			return fmt.Errorf("sqlite: complete Tool invocation %q: %w", invocation.CallID, err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return fmt.Errorf("sqlite: Tool invocation %q lost its completion ownership", invocation.CallID)
		}
		return nil
	})
}

const (
	owningRunSQL = `runs.session_id = ? AND runs.run_id = ? AND runs.state = ? AND runs.active_segment_id = ?`
	// Only a root Run answers the Session's conversation.
	answeredMessageSQL = `(SELECT max(seq) FROM messages WHERE messages.session_id = runs.session_id AND runs.parent_run_id = '')`
)

func (t *ToolInvocationStore) refuse(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, invocation runs.ToolInvocationCommit) error {
	return t.db.write(ctx, func(ctx context.Context) error {
		if err := instant.Validate(invocation.FinishedAt); err != nil {
			return fmt.Errorf("sqlite: Tool invocation times: %w", err)
		}
		publication := invocation.Publication
		encoded, err := encodeStoredJSON(publication.ModelResult)
		if err != nil {
			return fmt.Errorf("sqlite: encode exact Tool result: %w", err)
		}
		result, err := t.db.connection(ctx).ExecContext(ctx, `
		INSERT INTO tool_invocations(call_id, source_call_id, effect, item_id, session_id, run_id, segment_id, state, started_at, finished_at,
			result_digest, model_result, source_message_seq)
		SELECT ?, ?, ?, ?, runs.session_id, runs.run_id, runs.active_segment_id, ?, NULL, ?, ?, ?, `+answeredMessageSQL+`
		  FROM runs WHERE `+owningRunSQL,
			invocation.CallID, invocation.SourceCallID, invocation.Effect, invocation.ItemID, string(invocation.State),
			invocation.FinishedAt.UTC().UnixNano(), publication.Digest.String(), string(encoded),
			sessionID, runID, string(rundomain.Running), invocation.SegmentID)
		if err != nil {
			return fmt.Errorf("sqlite: refuse Tool invocation %q: %w", invocation.CallID, err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return fmt.Errorf("sqlite: Tool invocation %q has no owning active Run", invocation.CallID)
		}
		return nil
	})
}

func (t *ToolInvocationStore) finish(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, invocation runs.ToolInvocationCommit) error {
	return t.db.write(ctx, func(ctx context.Context) error {
		if err := instant.Validate(invocation.StartedAt, invocation.FinishedAt); err != nil {
			return fmt.Errorf("sqlite: Tool invocation times: %w", err)
		}
		result, err := t.db.connection(ctx).ExecContext(ctx, `UPDATE tool_invocations
		    SET state = ?, finished_at = ?
		  WHERE call_id = ? AND item_id = ? AND session_id = ? AND run_id = ? AND segment_id = ?
		    AND state = ? AND started_at = ?`, string(invocation.State), invocation.FinishedAt.UTC().UnixNano(), invocation.CallID, invocation.ItemID, sessionID, runID, invocation.SegmentID, string(runs.ToolInvocationStarted), invocation.StartedAt.UTC().UnixNano())
		if err != nil {
			return fmt.Errorf("sqlite: finish Tool invocation %q as %s: %w", invocation.CallID, invocation.State, err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect Tool invocation %q transition: %w", invocation.CallID, err)
		}
		if changed != 1 {
			return fmt.Errorf("sqlite: Tool invocation %q no longer owns its started transition", invocation.CallID)
		}
		return nil
	})
}

func (t *ToolInvocationStore) ListSession(ctx context.Context, sessionID identity.SessionID) ([]sessions.RecordedToolAttempt, error) {
	return scopedValue(ctx, t.db.read, func(ctx context.Context) ([]sessions.RecordedToolAttempt, error) {
		if err := validateResource("tool invocation", sessionID); err != nil {
			return nil, err
		}
		rows, err := t.db.connection(ctx).QueryContext(ctx, `
		SELECT call_id, source_call_id, effect, item_id, run_id, segment_id, state, started_at, finished_at
		  FROM tool_invocations
		 WHERE session_id = ? AND started_at IS NOT NULL
		 ORDER BY started_at, call_id, segment_id`, sessionID)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list session tool invocations: %w", err)
		}
		defer rows.Close()
		var records []sessions.RecordedToolAttempt
		for rows.Next() {
			var record sessions.RecordedToolAttempt
			attempt := &record.Invocation
			var startedAt int64
			var finishedAt sql.NullInt64
			if err := rows.Scan(&attempt.CallID, &attempt.SourceCallID, &attempt.Effect, &attempt.ItemID, &record.RunID, &attempt.SegmentID, &attempt.State, &startedAt, &finishedAt); err != nil {
				return nil, fmt.Errorf("sqlite: scan session tool invocation: %w", err)
			}
			if err := record.RunID.Validate(); err != nil {
				return nil, fmt.Errorf("sqlite: restore tool invocation: %w", err)
			}
			attempt.StartedAt = time.Unix(0, startedAt).UTC()
			if finishedAt.Valid {
				attempt.FinishedAt = time.Unix(0, finishedAt.Int64).UTC()
			}
			if err := attempt.Validate(); err != nil {
				return nil, fmt.Errorf("sqlite: restore trajectory Tool attempt: %w", err)
			}
			records = append(records, record)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: iterate session tool invocations: %w", err)
		}
		return records, nil
	})
}

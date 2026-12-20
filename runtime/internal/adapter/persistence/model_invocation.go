package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/instant"
)

type ModelInvocationStore struct{ db *database }

func newModelInvocationStore(db *database) *ModelInvocationStore {
	return &ModelInvocationStore{db: db}
}

func (m *ModelInvocationStore) ListOpenModelInvocations(ctx context.Context) ([]runs.OpenModelInvocation, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) ([]runs.OpenModelInvocation, error) {
		rows, err := m.db.connection(ctx).QueryContext(ctx, `
		SELECT session_id, run_id, segment_id, call_id, started_at, logical_purpose
		  FROM model_invocations
		 WHERE state = ? AND endpoint_json IS NULL
		 ORDER BY session_id, run_id, segment_id, call_id
	`, string(modelref.InvocationStarted))
		if err != nil {
			return nil, fmt.Errorf("sqlite: list started model invocations: %w", err)
		}
		defer rows.Close()
		var open []runs.OpenModelInvocation
		for rows.Next() {
			var invocation runs.OpenModelInvocation
			var rawPurpose string
			var startedAt int64
			if err := rows.Scan(&invocation.SessionID, &invocation.RunID, &invocation.SegmentID, &invocation.CallID, &startedAt, &rawPurpose); err != nil {
				return nil, fmt.Errorf("sqlite: scan started model invocation: %w", err)
			}
			if invocation.Purpose, err = rundomain.ParseModelCallPurpose(rawPurpose); err != nil {
				return nil, err
			}
			invocation.StartedAt = time.Unix(0, startedAt).UTC()
			open = append(open, invocation)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: iterate started model invocations: %w", err)
		}
		for index, invocation := range open {
			source, found, err := m.EndpointForCaller(ctx, invocation.CallID)
			if err != nil {
				return nil, err
			}
			if found {
				open[index].Endpoint = &source
			}
			if err := open[index].Validate(); err != nil {
				return nil, fmt.Errorf("sqlite: restore started model invocation: %w", err)
			}
		}
		return open, nil
	})
}

func (m *ModelInvocationStore) RecordModelInvocation(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, invocation runs.ModelInvocationCommit) error {
	if err := invocation.Validate(); err != nil {
		return err
	}
	if err := validateRunCoordinates("model invocation", sessionID, runID, invocation.SegmentID); err != nil {
		return err
	}
	if invocation.State == modelref.InvocationStarted {
		return m.start(ctx, sessionID, runID, invocation)
	}
	return m.finish(ctx, sessionID, runID, invocation)
}

func (m *ModelInvocationStore) start(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, invocation runs.ModelInvocationCommit) error {
	return m.db.write(ctx, func(ctx context.Context) error {
		if err := instant.Validate(invocation.StartedAt); err != nil {
			return fmt.Errorf("sqlite: model invocation start time: %w", err)
		}
		requested, err := encodeStoredJSON(invocation.Requested)
		if err != nil {
			return err
		}
		result, err := m.db.connection(ctx).ExecContext(ctx, `INSERT INTO model_invocations(
		   call_id, session_id, run_id, segment_id, state, started_at, finished_at, logical_purpose,logical_request)
		 SELECT ?, session_id, run_id, ?, ?, ?, NULL, ?,?
		   FROM runs
		  WHERE run_id = ? AND session_id = ? AND state = ? AND active_segment_id = ?`, invocation.CallID, invocation.SegmentID, string(modelref.InvocationStarted), invocation.StartedAt.UTC().UnixNano(), invocation.Purpose.String(), string(requested), runID, sessionID, string(rundomain.Running), invocation.SegmentID)
		if err != nil {
			return fmt.Errorf("sqlite: start model invocation %q: %w", invocation.CallID, err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect model invocation %q start: %w", invocation.CallID, err)
		}
		if changed != 1 {
			return fmt.Errorf("sqlite: model invocation %q has no owning active Run", invocation.CallID)
		}
		if invocation.Inputs.Opening {
			// Automatic Goal rounds have no opening user item.
			if _, err := m.db.connection(ctx).ExecContext(ctx, `UPDATE session_inputs SET applied_call_id=?
                WHERE run_id=? AND origin=? AND applied_call_id IS NULL`, invocation.CallID, runID, transcript.UserInputOpening); err != nil {
				return err
			}
		}
		for _, item := range invocation.Inputs.Items {
			result, err := m.db.connection(ctx).ExecContext(ctx, `UPDATE session_inputs SET applied_call_id=?
              WHERE run_id=? AND item_id=? AND applied_call_id IS NULL`, invocation.CallID, runID, item)
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if count != 1 {
				return errors.New("sqlite: input dispatch does not match an unapplied input")
			}
		}
		return nil
	})
}

func (m *ModelInvocationStore) finish(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, invocation runs.ModelInvocationCommit) error {
	return m.db.write(ctx, func(ctx context.Context) error {
		if err := instant.Validate(invocation.StartedAt, invocation.FinishedAt); err != nil {
			return fmt.Errorf("sqlite: model invocation times: %w", err)
		}
		evidence, err := encodeLogicalModelEvidence(invocation)
		if err != nil {
			return err
		}
		result, err := m.db.connection(ctx).ExecContext(ctx, `UPDATE model_invocations
		    SET state = ?, finished_at = ?, first_output_latency_millis = ?, outcome_evidence = ?
		  WHERE call_id = ? AND session_id = ? AND run_id = ? AND segment_id = ?
		    AND state = ? AND started_at = ?`, string(invocation.State), invocation.FinishedAt.UTC().UnixNano(), invocation.FirstOutputLatencyMillis, evidence, invocation.CallID, sessionID, runID, invocation.SegmentID, string(modelref.InvocationStarted), invocation.StartedAt.UTC().UnixNano())
		if err != nil {
			return fmt.Errorf("sqlite: finish model invocation %q as %s: %w", invocation.CallID, invocation.State, err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect model invocation %q transition: %w", invocation.CallID, err)
		}
		if changed != 1 {
			return fmt.Errorf("sqlite: model invocation %q no longer owns its started transition", invocation.CallID)
		}
		return nil
	})
}

func encodeLogicalModelEvidence(invocation runs.ModelInvocationCommit) (*string, error) {
	var value any
	switch {
	case invocation.CompletedUsage != nil:
		value = invocation.CompletedUsage
	case invocation.KnownResponse != nil:
		value = invocation.KnownResponse
	default:
		return nil, nil
	}
	data, err := encodeStoredJSON(value)
	if err != nil {
		return nil, err
	}
	return new(string(data)), nil
}

const modelInvocationColumns = `run_id, call_id, segment_id, logical_purpose, logical_request,state, started_at, finished_at, first_output_latency_millis, outcome_evidence`

func (m *ModelInvocationStore) LastInvocation(ctx context.Context, id identity.RunID) (sessions.InvocationPosition, error) {
	var pos sessions.InvocationPosition
	err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT started_at,call_id FROM model_invocations WHERE run_id=? AND endpoint_json IS NULL ORDER BY started_at DESC,call_id DESC LIMIT 1`, id).Scan(&pos.StartedAt, &pos.CallID)
	return pos, err
}

func (m *ModelInvocationStore) PageModelInvocations(ctx context.Context, runID identity.RunID, after, through sessions.InvocationPosition, limit int) ([]runs.ModelInvocationCommit, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) ([]runs.ModelInvocationCommit, error) {
		query := `SELECT ` + modelInvocationColumns + ` FROM model_invocations WHERE run_id = ? AND endpoint_json IS NULL`
		args := []any{runID}
		if after.CallID != "" {
			query += ` AND (started_at, call_id) > (?, ?)`
			args = append(args, after.StartedAt, after.CallID)
		}
		if through.CallID != "" {
			query += ` AND (started_at, call_id)<=(?,?)`
			args = append(args, through.StartedAt, through.CallID)
		}
		query += ` ORDER BY started_at ASC, call_id ASC LIMIT ?`
		args = append(args, limit)
		rows, err := m.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: page model invocations: %w", err)
		}
		defer rows.Close()
		var records []runs.ModelInvocationCommit
		for rows.Next() {
			record, err := scanModelInvocation(rows)
			if err != nil {
				return nil, err
			}
			records = append(records, record.Invocation)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: iterate model invocations: %w", err)
		}
		return records, nil
	})
}

func scanModelInvocation(row scanRow) (sessions.TrajectoryModel, error) {
	var value sessions.TrajectoryModel
	record := &value.Invocation
	var purpose, requested, state string
	var startedAt int64
	var finishedAt sql.NullInt64
	var evidence sql.NullString
	var latency sql.NullInt64
	if err := row.Scan(&value.RunID, &record.CallID, &record.SegmentID, &purpose, &requested, &state, &startedAt, &finishedAt, &latency, &evidence); err != nil {
		return sessions.TrajectoryModel{}, fmt.Errorf("sqlite: scan model invocation: %w", err)
	}
	if err := value.RunID.Validate(); err != nil {
		return sessions.TrajectoryModel{}, fmt.Errorf("sqlite: model invocation Run: %w", err)
	}
	var err error
	if record.Purpose, err = rundomain.ParseModelCallPurpose(purpose); err != nil {
		return sessions.TrajectoryModel{}, err
	}
	if err := decodeStoredJSON([]byte(requested), &record.Requested); err != nil {
		return sessions.TrajectoryModel{}, err
	}
	if err := record.Requested.ValidateExact(); err != nil {
		return sessions.TrajectoryModel{}, err
	}
	record.State = modelref.InvocationState(state)
	if evidence.Valid {
		var target any
		switch record.State {
		case modelref.InvocationCompleted:
			target = &record.CompletedUsage
		case modelref.InvocationFailed:
			target = &record.KnownResponse
		default:
			return sessions.TrajectoryModel{}, errors.New("sqlite: logical model evidence requires a completed or failed call")
		}
		if err := decodeStoredJSON([]byte(evidence.String), target); err != nil {
			return sessions.TrajectoryModel{}, err
		}
		if record.KnownResponse == nil && record.CompletedUsage == nil {
			return sessions.TrajectoryModel{}, errors.New("sqlite: null logical model evidence")
		}
	}
	if latency.Valid {
		record.FirstOutputLatencyMillis = new(latency.Int64)
	}
	record.StartedAt = time.Unix(0, startedAt).UTC()
	if finishedAt.Valid {
		record.FinishedAt = time.Unix(0, finishedAt.Int64).UTC()
	}
	if err := record.Validate(); err != nil {
		return sessions.TrajectoryModel{}, fmt.Errorf("sqlite: restore model invocation: %w", err)
	}
	return value, nil
}

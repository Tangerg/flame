package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence/transcriptjson"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (s *SessionStore) HistoryID(ctx context.Context, sessionID identity.SessionID) (string, error) {
	return s.db.sessionHistoryID(ctx, sessionID)
}
func (db *database) sessionHistoryID(ctx context.Context, sessionID identity.SessionID) (string, error) {
	var id string
	err := db.connection(ctx).QueryRowContext(ctx, `SELECT history_id FROM sessions WHERE id=?`, sessionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", session.ErrNotFound
	}
	return id, err
}

func (s *SessionStore) checkHistory(ctx context.Context, sessionID identity.SessionID, historyID string) error {
	current, err := s.HistoryID(ctx, sessionID)
	if err != nil {
		return err
	}
	if current != historyID {
		return sessions.ErrHistoryChanged
	}
	return nil
}

func (s *SessionStores) replaceHistoryID(ctx context.Context, sessionID identity.SessionID) error {
	_, err := s.db.connection(ctx).ExecContext(ctx, `UPDATE sessions SET history_id=lower(hex(randomblob(16))) WHERE id=?`, sessionID)
	return err
}

// Admission order survives delayed application. The index never owns a second
// copy of the body or a mutable disposition.
func (db *database) indexInput(ctx context.Context, sessionID identity.SessionID, runID identity.RunID, itemID identity.ItemID, origin transcript.UserInputOrigin, at time.Time, key string) error {
	result, err := db.connection(ctx).ExecContext(ctx, `INSERT INTO session_inputs(session_id,run_id,item_id,origin,accepted_at,command_key)
        VALUES (?,?,?,?,?,NULLIF(?,''))
        ON CONFLICT(item_id) DO UPDATE SET item_id=excluded.item_id
        WHERE session_inputs.session_id=excluded.session_id AND session_inputs.run_id=excluded.run_id
          AND session_inputs.origin=excluded.origin AND excluded.command_key IS NULL`, sessionID, runID, itemID, origin, at.UnixNano(), key)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("%w: input belongs to another admission", transcript.ErrIdentityConflict)
	}
	return nil
}

func (s *SessionStores) LastInputSequence(ctx context.Context, id identity.SessionID) (int64, error) {
	var through int64
	err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT coalesce(max(seq),0) FROM session_inputs WHERE session_id=?`, id).Scan(&through)
	return through, err
}

func (s *SessionStores) ReadInputs(ctx context.Context, q sessions.InputQuery) ([]sessions.InputRecord, error) {
	return scopedValue(ctx, s.readSnapshot, func(ctx context.Context) ([]sessions.InputRecord, error) {
		if err := s.sessions.checkHistory(ctx, q.SessionID, q.HistoryID); err != nil {
			return nil, err
		}
		return s.readInputs(ctx, q)
	})
}

// Only the model call that carries the input can attest to its delivery.
const inputEvidence = `
    i.archived_observation IS NOT NULL OR EXISTS(SELECT 1 FROM model_calls m WHERE m.id=i.applied_call_id AND m.run_id=i.run_id),
    coalesce(i.archived_observation='included',0) OR EXISTS(SELECT 1 FROM model_calls m WHERE m.id=i.applied_call_id AND m.run_id=i.run_id
        AND m.response IS NOT NULL)`

// RecordInputDispatch names the model call that carries inputs of a Run.
func (t *TranscriptStore) RecordInputDispatch(ctx context.Context, runID identity.RunID, dispatch runs.InputDispatch) error {
	return t.db.write(ctx, func(ctx context.Context) error {
		if dispatch.Opening {
			// Automatic Goal rounds have no opening user item.
			if _, err := t.db.connection(ctx).ExecContext(ctx, `UPDATE session_inputs SET applied_call_id=?
                WHERE run_id=? AND origin=? AND applied_call_id IS NULL`, dispatch.CallID, runID, transcript.UserInputOpening); err != nil {
				return err
			}
		}
		for _, item := range dispatch.Items {
			result, err := t.db.connection(ctx).ExecContext(ctx, `UPDATE session_inputs SET applied_call_id=?
              WHERE run_id=? AND item_id=? AND applied_call_id IS NULL`, dispatch.CallID, runID, item)
			if err != nil {
				return err
			}
			unapplied, err := rowsAffected(result)
			if err != nil {
				return err
			}
			if !unapplied {
				return fmt.Errorf("sqlite: input %q is not waiting for a model call", item)
			}
		}
		return nil
	})
}

func (s *SessionStores) readInputs(ctx context.Context, q sessions.InputQuery) ([]sessions.InputRecord, error) {
	query := `SELECT i.seq,i.item_id,i.origin,i.accepted_at,i.command_key,CASE WHEN ? THEN i.archived_body END,r.run_id,r.outcome,r.finished_at,h.occurred_at,` + inputEvidence + `
        FROM session_inputs i JOIN runs r ON r.run_id=i.run_id
        LEFT JOIN history_items h ON h.item_id=i.item_id AND h.session_id=i.session_id AND h.run_id=i.run_id
        WHERE i.session_id=? AND i.seq>? AND r.parent_run_id=''`
	material := !q.ItemID.IsZero() || q.IncludeBlocks
	args := []any{material, q.SessionID, q.After}
	if q.Through > 0 {
		query += " AND i.seq<=?"
		args = append(args, q.Through)
	}
	if !q.ItemID.IsZero() {
		query += " AND i.item_id=?"
		args = append(args, q.ItemID)
	}
	if !q.RootRunID.IsZero() {
		query += " AND i.run_id=?"
		args = append(args, q.RootRunID)
	}
	rows, err := s.db.connection(ctx).QueryContext(ctx, query+" ORDER BY i.seq", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var inputs []sessions.InputRecord
	var keys []sql.NullString
	for rows.Next() {
		var input sessions.InputRecord
		var at, end int64
		var applied sql.NullInt64
		var key sql.NullString
		var archived []byte
		if err := rows.Scan(&input.Sequence, &input.ItemID, &input.Origin, &at, &key, &archived, &input.RootRunID, &input.Outcome, &end, &applied, &input.DispatchRecorded, &input.ResponseRecorded); err != nil {
			return nil, err
		}
		input.AcceptedAt = time.Unix(0, at).UTC()
		if end != 0 {
			input.RootFinishedAt = time.Unix(0, end).UTC()
		}
		if applied.Valid {
			input.AppliedAt = time.Unix(0, applied.Int64).UTC()
		}
		if q.Disposition != "" && input.Disposition() != q.Disposition {
			continue
		}
		if len(archived) > 0 {
			var body transcriptjson.Input
			if err := decodeStoredJSON(archived, &body); err != nil {
				return nil, err
			}
			input.Blocks = body.Blocks()
		}
		inputs = append(inputs, input)
		keys = append(keys, key)
		if q.Limit > 0 && len(inputs) == q.Limit {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if !material {
		return inputs, nil
	}
	for index := range inputs {
		input := &inputs[index]
		if !input.AppliedAt.IsZero() {
			item, ok, err := s.transcript.Item(ctx, input.ItemID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, errors.New("sqlite: missing applied input")
			}
			user, ok := item.Body().(transcript.UserMessageBody)
			if !ok {
				return nil, errors.New("sqlite: expected a user message")
			}
			input.Blocks = user.Content
			continue
		}
		if len(input.Blocks) > 0 {
			continue
		}
		record, err := s.commandAcceptances.Lookup(ctx, keys[index].String)
		if err != nil {
			return nil, err
		}
		accepted, ok := record.Accepted()
		if !ok || !record.RetainsMaterial() || accepted.UserItemID != input.ItemID || accepted.SessionID != q.SessionID || accepted.RunID != input.RootRunID {
			return nil, errors.New("sqlite: input admission is missing its receipt")
		}
		input.Blocks = accepted.SteerInput
	}
	return inputs, nil
}

// Restored history has no local admission command or billing ledger.
// Preserve an unapplied body only when no committed Item owns the bytes.
func (s *SessionStores) restoreInputs(ctx context.Context, id identity.SessionID, inputs []sessions.InputRecord) error {
	for _, input := range inputs {
		var body []byte
		if input.AppliedAt.IsZero() {
			value, err := transcriptjson.CaptureInput(input.Blocks)
			if err != nil {
				return err
			}
			body, err = encodeStoredJSON(value)
			if err != nil {
				return err
			}
		}
		observation := ""
		if input.ResponseRecorded {
			observation = "included"
		} else if input.DispatchRecorded {
			observation = "sent"
		}
		_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO session_inputs(session_id,run_id,item_id,origin,accepted_at,archived_body,archived_observation)
    VALUES (?,?,?,?,?,?,nullif(?,''))`, id, input.RootRunID, input.ItemID, input.Origin, input.AcceptedAt.UnixNano(), body, observation)
		if err != nil {
			return err
		}
	}
	return nil
}

package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (s *SessionStore) HistoryID(ctx context.Context, sessionID identity.SessionID) (string, error) {
	var id string
	err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT history_id FROM sessions WHERE id=?`, sessionID).Scan(&id)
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

func (s *SessionStores) ReadInputs(ctx context.Context, q sessions.InputQuery) ([]sessions.InputRecord, error) {
	return scopedValue(ctx, s.readSnapshot, func(ctx context.Context) ([]sessions.InputRecord, error) {
		if err := s.sessions.checkHistory(ctx, q.SessionID, q.HistoryID); err != nil {
			return nil, err
		}
		return s.readInputs(ctx, q)
	})
}

const inputEvidence = `
    EXISTS(SELECT 1 FROM endpoint_inputs ei WHERE ei.item_id=i.item_id),
    EXISTS(SELECT 1 FROM endpoint_inputs ei JOIN model_invocations m ON m.call_id=ei.call_id
        WHERE ei.item_id=i.item_id AND m.outcome_evidence IS NOT NULL)`

func (s *SessionStores) readInputs(ctx context.Context, q sessions.InputQuery) ([]sessions.InputRecord, error) {
	query := `SELECT i.seq,i.item_id,i.origin,i.accepted_at,i.command_key,r.run_id,r.outcome,r.finished_at,h.occurred_at,` + inputEvidence + `
        FROM session_inputs i JOIN runs r ON r.run_id=i.run_id
        LEFT JOIN history_items h ON h.item_id=i.item_id AND h.session_id=i.session_id AND h.run_id=i.run_id
        WHERE i.session_id=? AND i.seq>? AND r.parent_run_id=''`
	args := []any{q.SessionID, q.After}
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
		if err := rows.Scan(&input.Sequence, &input.ItemID, &input.Origin, &at, &key, &input.RootRunID, &input.Outcome, &end, &applied, &input.DispatchRecorded, &input.ResponseRecorded); err != nil {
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
	if q.ItemID.IsZero() {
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

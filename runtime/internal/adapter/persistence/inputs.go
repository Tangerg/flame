package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

// Admission fixes block order. Its position gives each attachment a
// stable address even if the input never reaches the transcript.
type inputBlock struct {
	Kind      transcript.ContentKind `json:"kind"`
	Text      string                 `json:"text,omitempty"`
	MediaType string                 `json:"mediaType,omitempty"`
	Label     string                 `json:"label,omitempty"`
	Name      string                 `json:"name,omitempty"`
}

func (b inputBlock) content(data []byte) transcript.ContentBlock {
	return transcript.ContentBlock{
		Kind: b.Kind, Text: b.Text, MediaType: b.MediaType, Label: b.Label, Name: b.Name, Bytes: data,
	}
}

var inputBlocks = sqljson.New[[]inputBlock]("blocks")
var selectedBlock = sqljson.New[inputBlock]("block")

const inputColumns = `COALESCE(i.origin, ''), i.blocks`

func (db *database) scanInputBody(ctx context.Context, row scanRow, id *identity.ItemID, body *transcript.UserMessageBody, more ...any) error {
	var blocks *[]inputBlock
	fields := []any{id, &body.Origin, inputBlocks.OrNull().Into(&blocks)}
	if err := row.Scan(append(fields, more...)...); err != nil || blocks == nil {
		return err
	}
	body.Content = make([]transcript.ContentBlock, len(*blocks))
	var hasMedia bool
	for i, b := range *blocks {
		body.Content[i] = b.content(nil)
		if b.Kind == transcript.ImageContent || b.Kind == transcript.AttachmentContent {
			hasMedia = true
		}
	}
	if !hasMedia {
		return nil
	}
	return db.eachRow(ctx, `SELECT part,data FROM input_media WHERE item_id=?`, []any{*id}, func(row scanRow) error {
		var part int
		var data []byte
		if err := row.Scan(&part, &data); err != nil {
			return err
		}
		if part < 0 || part >= len(body.Content) {
			return fmt.Errorf("input %q has no block %d", *id, part)
		}
		body.Content[part].Bytes = data
		return nil
	})
}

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

func (s *SessionStore) CheckHistory(ctx context.Context, sessionID identity.SessionID, historyID string) error {
	current, err := s.HistoryID(ctx, sessionID)
	if err != nil {
		return err
	}
	if current != historyID {
		return sessions.ErrHistoryChanged
	}
	return nil
}

// An admission owns the original content for the lifetime of its Run. Its
// position in the transcript is assigned separately, when the input applies.
func (db *database) insertInput(ctx context.Context, sessionID identity.SessionID, input sessions.InputRecord) error {
	blocks := make([]inputBlock, len(input.Body.Content))
	for i, b := range input.Body.Content {
		blocks[i] = inputBlock{
			Kind: b.Kind, Text: b.Text, MediaType: b.MediaType, Label: b.Label, Name: b.Name,
		}
	}
	_, err := db.connection(ctx).ExecContext(ctx, `INSERT INTO session_inputs(
		session_id, run_id, item_id, origin, accepted_at, blocks, archived_observation
	) VALUES (?, ?, ?, ?, ?, ?, nullif(?, ''))`, sessionID, input.RootRunID, input.ItemID,
		input.Body.Origin, input.AcceptedAt.UnixNano(), inputBlocks.Of(blocks), input.Evidence)
	if isUniqueViolation(err) {
		return fmt.Errorf("%w: input %q: %w", transcript.ErrIdentityConflict, input.ItemID, err)
	}
	if err != nil {
		return err
	}
	for part, b := range input.Body.Content {
		if len(b.Bytes) == 0 {
			continue
		}
		if _, err := db.connection(ctx).ExecContext(ctx, `INSERT INTO input_media(item_id,part,data) VALUES (?,?,?)`,
			input.ItemID, part, b.Bytes); err != nil {
			return err
		}
	}
	return nil
}

// Only the model call that carries the input can attest to its delivery.
const inputEvidence = `coalesce(i.archived_observation,
    (SELECT CASE WHEN m.response IS NULL THEN '` + string(sessions.InputDispatched) + `' ELSE '` + string(sessions.InputIncluded) + `' END
     FROM model_calls m WHERE m.id=i.applied_call_id AND m.run_id=i.run_id), '')`

func (t *TranscriptStore) HasInput(ctx context.Context, id identity.SessionID, itemID identity.ItemID) (bool, error) {
	var present bool
	err := t.db.connection(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM session_inputs WHERE session_id=? AND item_id=?)`, id, itemID).Scan(&present)
	return present, err
}

func (t *TranscriptStore) InputAttachment(ctx context.Context, id identity.SessionID, itemID identity.ItemID, part int) (transcript.ContentBlock, error) {
	const query = `SELECT i.blocks -> m.part, m.data
		FROM session_inputs i JOIN input_media m ON m.item_id=i.item_id
		WHERE i.session_id=? AND i.item_id=? AND m.part=?`
	var block inputBlock
	var data []byte
	err := t.db.connection(ctx).QueryRowContext(ctx, query, id, itemID, part).Scan(selectedBlock.Into(&block), &data)
	if errors.Is(err, sql.ErrNoRows) {
		return transcript.ContentBlock{}, sessions.ErrInputUnavailable
	}
	if err != nil {
		return transcript.ContentBlock{}, err
	}
	value := block.content(data)
	return value, value.ValidateUserInput()
}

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
				return fmt.Errorf("persistence: input %q is not waiting for a model call", item)
			}
		}
		return nil
	})
}

// InputsForDispatch follows the order in Scope's committed model request.
func (s *ExecutorCheckpointStore) InputsForDispatch(ctx context.Context, runID identity.RunID, order []identity.ItemID) ([]runs.AppliedUserInput, error) {
	ids, err := idList(order)
	if err != nil {
		return nil, err
	}
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]runs.AppliedUserInput, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT i.item_id, `+inputColumns+`
			FROM json_each(?) AS signal JOIN session_inputs i ON i.item_id=signal.value
			WHERE i.run_id=? AND i.applied_call_id IS NULL AND i.origin IN (?,?)
			ORDER BY signal.key`, ids, runID, transcript.UserInputSteer, transcript.UserInputResume)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		inputs := make([]runs.AppliedUserInput, 0, len(order))
		for rows.Next() {
			var input runs.AppliedUserInput
			if err := s.db.scanInputBody(ctx, rows, &input.ItemID, &input.Body); err != nil {
				return nil, err
			}
			if err := input.Body.Validate(); err != nil {
				return nil, err
			}
			inputs = append(inputs, input)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(inputs) != len(order) {
			return nil, fmt.Errorf("persistence: missing input for run %q", runID)
		}
		return inputs, nil
	})
}

const inputSelect = `SELECT i.item_id, ` + inputColumns + `,i.seq,i.accepted_at,r.run_id,r.outcome,r.updated_at,h.occurred_at,` + inputEvidence + `
 FROM session_inputs i JOIN runs r ON r.run_id=i.run_id
 LEFT JOIN history_items h ON h.item_id=i.item_id AND h.session_id=i.session_id AND h.run_id=i.run_id
 WHERE i.session_id=? AND r.parent_run_id IS NULL`

const unappliedInputSelect = inputSelect + " AND h.item_id IS NULL"

func (s *SessionStores) ReadInput(ctx context.Context, id identity.SessionID, historyID string, itemID identity.ItemID) (sessions.InputRecord, error) {
	return scopedValue(ctx, s.readSnapshot, func(ctx context.Context) (sessions.InputRecord, error) {
		if err := s.sessions.CheckHistory(ctx, id, historyID); err != nil {
			return sessions.InputRecord{}, err
		}
		row := s.db.connection(ctx).QueryRowContext(ctx, inputSelect+" AND i.item_id=?", id, itemID)
		input, err := s.db.scanInput(ctx, row)
		if errors.Is(err, sql.ErrNoRows) {
			return sessions.InputRecord{}, sessions.ErrInputUnavailable
		}
		return input, err
	})
}

func (s *SessionStores) UnappliedInputs(ctx context.Context, id identity.SessionID, roots []identity.RunID) ([]sessions.InputRecord, error) {
	ids, err := idList(roots)
	if err != nil {
		return nil, err
	}
	return scopedValue(ctx, s.readSnapshot, func(ctx context.Context) ([]sessions.InputRecord, error) {
		return s.listInputs(ctx, unappliedInputSelect+" AND i.run_id IN (SELECT value FROM json_each(?))", id, ids)
	})
}

func (s *SessionStores) listInputs(ctx context.Context, query string, args ...any) ([]sessions.InputRecord, error) {
	rows, err := s.db.connection(ctx).QueryContext(ctx, query+" ORDER BY i.seq", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var inputs []sessions.InputRecord
	for rows.Next() {
		input, err := s.db.scanInput(ctx, rows)
		if err != nil {
			return nil, err
		}
		inputs = append(inputs, input)
	}
	return inputs, rows.Err()
}

func (db *database) scanInput(ctx context.Context, row scanRow) (sessions.InputRecord, error) {
	var input sessions.InputRecord
	var at, updated int64
	var applied sql.NullInt64
	if err := db.scanInputBody(ctx, row, &input.ItemID, &input.Body, &input.Sequence, &at,
		&input.RootRunID, &input.Outcome, &updated, &applied, &input.Evidence); err != nil {
		return sessions.InputRecord{}, err
	}
	if err := input.Body.Validate(); err != nil {
		return sessions.InputRecord{}, fmt.Errorf("persistence: decode input %q: %w", input.ItemID, err)
	}
	input.AcceptedAt = time.Unix(0, at).UTC()
	input.RootUpdatedAt = time.Unix(0, updated).UTC()
	if applied.Valid {
		input.AppliedAt = time.Unix(0, applied.Int64).UTC()
	}
	return input, nil
}

func (s *SessionStores) restoreInputs(ctx context.Context, id identity.SessionID, inputs []sessions.InputRecord) error {
	for _, input := range inputs {
		if err := s.db.insertInput(ctx, id, input); err != nil {
			return err
		}
	}
	return nil
}

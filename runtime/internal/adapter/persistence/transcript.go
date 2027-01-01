package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type TranscriptStore struct{ db *database }

func newTranscriptStore(db *database) *TranscriptStore {
	return &TranscriptStore{db: db}
}

func (t *TranscriptStore) AppendItem(ctx context.Context, item transcript.Item) error {
	return t.db.write(ctx, func(ctx context.Context) error {
		if _, hasRef := item.ToolResultRef(); hasRef {
			return fmt.Errorf("persistence: cannot append item %q without its offload body", item.ID())
		}
		err := t.insertItem(ctx, item)
		if errors.Is(err, transcript.ErrIdentityConflict) {
			current, found, readErr := t.storedItem(ctx, item.ID())
			if readErr != nil {
				return readErr
			}
			if found && current.Equal(item) {
				return nil
			}
		}
		if err != nil {
			return err
		}
		body, admitted := item.InputAdmission()
		if !admitted {
			return nil
		}
		return t.db.insertInput(ctx, item.SessionID(), sessions.InputRecord{
			ItemID: item.ID(), RootRunID: item.RunID(), AcceptedAt: item.OccurredAt(), Body: body,
		})
	})
}

type replacementMode uint8

const (
	replaceExisting replacementMode = iota
	settleOrInsert
)

func (t *TranscriptStore) ReplaceItem(ctx context.Context, change transcript.Replacement) error {
	return t.replaceItem(ctx, change, replaceExisting)
}

// A tool may finish in the same commit that first publishes it.
func (t *TranscriptStore) SettleItem(ctx context.Context, settlement transcript.Replacement) error {
	return t.replaceItem(ctx, settlement, settleOrInsert)
}

func (t *TranscriptStore) replaceItem(ctx context.Context, change transcript.Replacement, mode replacementMode) error {
	return t.db.write(ctx, func(ctx context.Context) error {
		item := change.State()
		current, found, err := t.storedItem(ctx, item.ID())
		if err != nil {
			return err
		}
		switch {
		case !found && mode == replaceExisting:
			return fmt.Errorf("persistence: replace history item %q: not found", item.ID())
		case !found:
			err = t.insertItem(ctx, item)
		case !current.Equal(change.Expected()):
			return fmt.Errorf("%w: item %q changed after its writer read it", transcript.ErrIdentityConflict, item.ID())
		default:
			err = t.updateItem(ctx, item)
		}
		if err != nil {
			return err
		}
		return t.writeToolResult(ctx, item, change.ToolResult())
	})
}

func (t *TranscriptStore) insertItem(ctx context.Context, item transcript.Item) error {
	payload, err := newTranscriptItemPayload(item)
	if err != nil {
		return err
	}
	_, err = t.db.connection(ctx).ExecContext(ctx, `INSERT INTO history_items(session_id, run_id, item_id, occurred_at, payload)
		VALUES (?, ?, ?, ?, ?)`, item.SessionID(), item.RunID(), item.ID(), item.OccurredAt().UnixNano(), itemPayload.Of(payload))
	if isUniqueViolation(err) {
		return fmt.Errorf("%w: history item %q: %w", transcript.ErrIdentityConflict, item.ID(), err)
	}
	if err != nil {
		return fmt.Errorf("persistence: insert history item %q: %w", item.ID(), err)
	}
	return nil
}

func (t *TranscriptStore) updateItem(ctx context.Context, item transcript.Item) error {
	payload, err := newTranscriptItemPayload(item)
	if err != nil {
		return err
	}
	_, err = t.db.connection(ctx).ExecContext(ctx, `UPDATE history_items SET payload=?, revision=revision+1 WHERE item_id=?`,
		itemPayload.Of(payload), item.ID())
	if err != nil {
		return fmt.Errorf("persistence: update history item %q: %w", item.ID(), err)
	}
	return nil
}

func (t *TranscriptStore) storedItem(ctx context.Context, itemID identity.ItemID) (transcript.Item, bool, error) {
	var stored storedTranscriptRow
	row := t.db.connection(ctx).QueryRowContext(ctx, `SELECT `+storedTranscriptColumns+` `+storedTranscriptFrom+` WHERE h.item_id = ?`, itemID)
	err := t.db.scanInputBody(ctx, row, &stored.ItemID, &stored.input, stored.itemFields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return transcript.Item{}, false, nil
	}
	if err != nil {
		return transcript.Item{}, false, fmt.Errorf("persistence: inspect history item %q: %w", itemID, err)
	}
	item, err := stored.restore()
	if err != nil {
		return transcript.Item{}, false, err
	}
	return item, true, nil
}

func (t *TranscriptStore) writeToolResult(ctx context.Context, item transcript.Item, blob *transcript.ToolResultBlob) error {
	ref, hasRef := item.ToolResultRef()
	if hasRef != (blob != nil) {
		return fmt.Errorf("persistence: history item %q requires its offload reference and body together", item.ID())
	}
	if blob == nil {
		return nil
	}
	if err := blob.Validate(); err != nil {
		return fmt.Errorf("persistence: history item %q offload: %w", item.ID(), err)
	}
	if blob.ID != ref.ID || blob.SessionID != item.SessionID() {
		return fmt.Errorf("persistence: history item %q offload body has a different identity", item.ID())
	}
	itemID := item.ID()
	q := t.db.connection(ctx)
	createdAt := blob.CreatedAt.UnixNano()
	result, err := q.ExecContext(ctx, `INSERT INTO tool_result_blobs(item_id, session_id, id, model_only, body, created_at_ns)
	 VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, itemID, blob.SessionID, ref.ID, ref.ModelOnly, blob.Body, createdAt)
	if err != nil {
		return fmt.Errorf("persistence: write tool result %q: %w", ref.ID, err)
	}
	written, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("persistence: inspect tool result write: %w", err)
	}
	if written == 1 {
		return nil
	}
	var same bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tool_result_blobs
	 WHERE item_id = ? AND session_id = ? AND id = ? AND model_only = ? AND body = ? AND created_at_ns = ?)`,
		itemID, blob.SessionID, ref.ID, ref.ModelOnly, blob.Body, createdAt).Scan(&same); err != nil {
		return fmt.Errorf("persistence: inspect tool result conflict: %w", err)
	}
	if !same {
		return fmt.Errorf("%w: offload %q conflicts with the body or owner in session %q", transcript.ErrToolResultIdentityConflict, ref.ID, blob.SessionID)
	}
	return nil
}

func (t *TranscriptStore) Item(ctx context.Context, itemID identity.ItemID) (transcript.Item, bool, error) {
	return scopedPair(ctx, t.db.read, func(ctx context.Context) (transcript.Item, bool, error) {
		if err := itemID.Validate(); err != nil {
			return transcript.Item{}, false, fmt.Errorf("persistence: history item: %w", err)
		}
		row := t.db.connection(ctx).QueryRowContext(ctx, `SELECT `+visibleTranscriptColumns+` `+storedTranscriptFrom+`
		  WHERE h.item_id = ?`, itemID)
		item, err := t.scanTranscriptItem(ctx, row)
		if errors.Is(err, sql.ErrNoRows) {
			return transcript.Item{}, false, nil
		}
		if err != nil {
			return transcript.Item{}, false, err
		}
		return item, true, nil
	})
}

func (t *TranscriptStore) ItemsByID(ctx context.Context, ids []identity.ItemID) (map[identity.ItemID]transcript.Item, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	keys, err := idList(ids)
	if err != nil {
		return nil, err
	}
	return scopedValue(ctx, t.db.read, func(ctx context.Context) (map[identity.ItemID]transcript.Item, error) {
		items := make(map[identity.ItemID]transcript.Item, len(ids))
		err := t.db.eachRow(ctx, `SELECT `+visibleTranscriptColumns+` `+storedTranscriptFrom+`
          WHERE h.item_id IN (SELECT value FROM json_each(?))`, []any{keys}, func(row scanRow) error {
			item, err := t.scanTranscriptItem(ctx, row)
			if err != nil {
				return err
			}
			items[item.ID()] = item
			return nil
		})
		return items, err
	})
}

func (t *TranscriptStore) List(ctx context.Context, sessionID identity.SessionID) ([]transcript.Item, error) {
	return t.listMatching(ctx, "h.session_id=?", sessionID)
}

// Unresolved lists the calls that hold the Session.
func (t *TranscriptStore) Unresolved(ctx context.Context, sessionID identity.SessionID) ([]transcript.Item, error) {
	return t.listMatching(ctx, `h.session_id=? AND `+unknownOutcome+` AND json_type(payload, '$.acknowledgedAt') IS NULL`, sessionID)
}

func (t *TranscriptStore) UnknownOutcomes(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) ([]transcript.Item, error) {
	return t.listMatching(ctx, `h.session_id=? AND h.run_id=? AND `+unknownOutcome, sessionID, runID)
}

// Select positions first so SQLite can use the Run index without sorting
// payloads or loading inputs and tool results past the cut.
func (t *TranscriptStore) forkTranscript(ctx context.Context, id identity.SessionID, through int64, inputs []sessions.InputRecord) ([]transcript.Item, []transcript.ToolResultBlob, error) {
	admissions := indexForkInputs(inputs)
	var items []transcript.Item
	var bodies []transcript.ToolResultBlob
	err := t.db.eachRow(ctx, `SELECT h.item_id, `+itemColumns+`, b.body, b.created_at_ns `+itemFrom+`
   WHERE h.seq IN (SELECT item.seq FROM runs r JOIN history_items item ON item.run_id=r.run_id
     WHERE r.session_id=? AND r.seq<=?)
   ORDER BY h.seq`, []any{id, through}, func(row scanRow) error {
		var stored storedTranscriptRow
		var body sql.NullString
		var created sql.NullInt64
		values := append([]any{&stored.ItemID}, stored.itemFields()...)
		if err := row.Scan(append(values, &body, &created)...); err != nil {
			return fmt.Errorf("persistence: read fork item %q: %w", stored.ItemID, err)
		}
		item, err := admissions.restore(stored)
		if err != nil {
			return err
		}
		items = append(items, item)
		if ref, ok := item.ToolResultRef(); ok {
			bodies = append(bodies, transcript.ToolResultBlob{ID: ref.ID, SessionID: id, Body: body.String, CreatedAt: time.Unix(0, created.Int64).UTC()})
		}
		return nil
	})
	return items, bodies, err
}

const (
	activeRunIDs         = `(SELECT run_id FROM runs WHERE session_id=? AND ` + nonTerminalRunPredicate + `)`
	runningItem          = `status = '` + string(transcript.ItemRunning) + `'`
	activeItemCandidates = runningItem + ` OR kind = '` + string(transcript.UserMessage) + `'`

	recordedTool        = `json_extract(payload, '$.tool.identity')`
	completedToolResult = `kind = 'toolCall' AND status = 'completed'`
	unknownOutcome      = `kind = 'toolCall' AND json_extract(payload, '$.failure.kind') = '` + string(tool.FailureUnknown) + `'`
)

func (t *TranscriptStore) listMatching(ctx context.Context, filter string, args ...any) ([]transcript.Item, error) {
	return scopedValue(ctx, t.db.read, func(ctx context.Context) ([]transcript.Item, error) {
		query := `SELECT ` + visibleTranscriptColumns + ` ` + storedTranscriptFrom + ` WHERE ` + filter + ` ORDER BY h.seq`
		rows, err := t.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("persistence: list history items: %w", err)
		}
		defer rows.Close()
		items := []transcript.Item{}
		for rows.Next() {
			item, err := t.scanTranscriptItem(ctx, rows)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, rows.Err()
	})
}

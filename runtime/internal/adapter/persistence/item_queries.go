package persistence

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const itemKindSQL = `CASE json_extract(h.payload,'$.kind')
    WHEN 'userMessage' THEN 'user'
    WHEN 'agentMessage' THEN 'assistant'
    WHEN 'toolCall' THEN 'tool'
    WHEN 'question' THEN CASE WHEN json_type(h.payload,'$.question.review') IS NULL THEN 'question' ELSE 'planReview' END
    WHEN 'compaction' THEN 'compaction'
    END`

const settledAtSQL = `COALESCE(json_extract(h.payload,'$.finishedAt'),h.occurred_at)`

func itemRecordSQL(columns string) string {
	return `SELECT h.seq,h.revision,s.history_id,` + settledAtSQL + `,` + columns + `,
    COALESCE(i.seq,0),COALESCE(i.accepted_at,0),r.finished_at,r.outcome,` + inputEvidence + `,
    (SELECT json_group_array(child.run_id ORDER BY child.created_at,child.run_id) FROM runs child
     WHERE child.parent_run_id=h.run_id AND child.spawned_by_item_id=h.item_id),
    CASE WHEN json_extract(h.payload,'$.kind')='compaction' THEN
        (SELECT prior.item_id FROM history_items prior JOIN runs prior_run ON prior_run.run_id=prior.run_id
         WHERE prior.session_id=h.session_id AND prior.seq<h.seq AND json_extract(prior.payload,'$.kind')!='reasoning'
           AND (prior.run_id=h.run_id OR (r.parent_run_id IS NULL AND prior_run.parent_run_id IS NULL))
         ORDER BY prior.seq DESC LIMIT 1) END
    ` + storedTranscriptFrom + `
    JOIN sessions s ON s.id=h.session_id
    JOIN runs r ON r.run_id=h.run_id
    WHERE json_extract(h.payload,'$.kind')!='reasoning'`
}

func (t *TranscriptStore) LastOrdinal(ctx context.Context, id identity.SessionID) (int64, error) {
	query := `SELECT coalesce(max(seq),0) FROM history_items`
	var args []any
	if !id.IsZero() {
		query += " WHERE session_id=?"
		args = append(args, id)
	}
	var through int64
	err := t.db.connection(ctx).QueryRowContext(ctx, query, args...).Scan(&through)
	return through, err
}

func (t *TranscriptStore) WalkItems(ctx context.Context, f sessions.ItemFilter, after sessions.ItemPosition, limit int, visit sessions.ItemConsumer) (sessions.ItemPosition, error) {
	return t.walkItems(ctx, visibleTranscriptColumns, f, after, limit, visit)
}

func (t *TranscriptStore) walkItems(ctx context.Context, columns string, f sessions.ItemFilter, after sessions.ItemPosition, limit int, visit sessions.ItemConsumer) (sessions.ItemPosition, error) {
	query := itemRecordSQL(columns)
	var args []any
	if !f.SessionID.IsZero() {
		query += " AND h.session_id=? AND s.history_id=?"
		args = append(args, f.SessionID, f.HistoryID)
	}
	if f.Beyond > 0 {
		query += " AND h.seq>?"
		args = append(args, f.Beyond)
	}
	if f.Through > 0 {
		query += " AND h.seq<=?"
		args = append(args, f.Through)
	}
	if f.AfterRevision != nil {
		wanted, err := json.Marshal(f.AfterRevision)
		if err != nil {
			return sessions.ItemPosition{}, err
		}
		query += ` AND h.seq IN (SELECT item.seq FROM json_each(?) known
            JOIN history_items item ON item.item_id=known.key WHERE item.revision>known.value)`
		args = append(args, string(wanted))
	}
	if f.Active {
		query += ` AND ` + activeRunItems + ` AND (
            json_extract(h.payload,'$.status')=? OR (i.item_id IS NOT NULL AND ` + inputEvidence + `!=?))`
		args = append(args, f.SessionID, transcript.ItemRunning, sessions.InputIncluded)
	}
	if !f.RunID.IsZero() {
		if f.IncludeChildren {
			query += ` AND h.run_id IN ` + runSubtree
		} else {
			query += " AND h.run_id=?"
		}
		args = append(args, f.RunID)
	} else if !f.IncludeChildren {
		query += " AND r.parent_run_id IS NULL"
	}
	if len(f.Kinds) > 0 {
		query += " AND (" + itemKindSQL + ") IN (" + placeholders(len(f.Kinds)) + ")"
		for _, kind := range f.Kinds {
			args = append(args, kind)
		}
	}
	direction, comparison := " DESC", " < "
	if f.Order == transcript.OldestFirst {
		direction, comparison = " ASC", " > "
	}
	if !f.ResultsOf.IsZero() {
		wanted, err := framevalue.EncodeJSON(f.ResultsOf)
		if err != nil {
			return sessions.ItemPosition{}, err
		}
		// A fork copies history without executing a second invocation.
		query += " AND " + completedToolResult + " AND " + recordedTool + `=?
            AND EXISTS (SELECT 1 FROM tool_invocations t WHERE t.item_id=h.item_id AND t.session_id=h.session_id AND t.state=?)`
		args = append(args, wanted.String(), runs.ToolInvocationCompleted)
		if !after.ItemID.IsZero() {
			query += " AND (" + settledAtSQL + ",h.item_id)" + comparison + "(?,?)"
			args = append(args, after.SettledAt, after.ItemID)
		}
		query += " ORDER BY " + settledAtSQL + direction + ",h.item_id" + direction
	} else {
		if after.Ordinal != 0 {
			query += " AND h.seq" + comparison + "?"
			args = append(args, after.Ordinal)
		}
		query += " ORDER BY h.seq" + direction
	}
	if limit != sessions.UnlimitedItems {
		query += " LIMIT ?"
		args = append(args, limit+1)
	}
	rows, err := t.db.connection(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return sessions.ItemPosition{}, fmt.Errorf("persistence: read item window: %w", err)
	}
	defer rows.Close()
	var last sessions.ItemPosition
	for count := 0; rows.Next(); count++ {
		// The extra row proves there is another page. Its body may be large.
		if count == limit {
			return last, nil
		}
		row, err := readItemRecord(rows)
		if err != nil {
			return sessions.ItemPosition{}, err
		}
		accepted, err := visit(row)
		if err != nil {
			return sessions.ItemPosition{}, err
		}
		if !accepted {
			if count == 0 {
				return sessions.ItemPosition{}, sessions.ErrItemExceedsWindow
			}
			return last, nil
		}
		last = row.Position
	}
	return sessions.ItemPosition{}, rows.Err()
}

func readItemRecord(row scanRow) (sessions.ItemRecord, error) {
	var out sessions.ItemRecord
	var stored storedTranscriptRow
	var input sessions.InputRecord
	var accepted, finished int64
	var children string
	values := []any{&out.Position.Ordinal, &out.Revision, &out.HistoryID, &out.Position.SettledAt}
	values = append(values, stored.fields()...)
	values = append(values, &stored.displayBody, &input.Sequence, &accepted, &finished, &input.Outcome, &input.Evidence, &children, &out.ThroughItemID)
	if err := row.Scan(values...); err != nil {
		return out, fmt.Errorf("persistence: scan item record %q: %w", stored.ItemID, err)
	}
	item, err := stored.restore()
	if err != nil {
		return out, err
	}
	out.Item = item
	out.Position.ItemID = item.ID()
	switch item.Kind() {
	case transcript.UserMessage:
		if input.Sequence == 0 {
			return out, errors.New("persistence: user item lacks its input admission")
		}
		input.RootRunID = item.RunID()
		input.ItemID = item.ID()
		input.Body = transcript.UserMessageBody{Origin: stored.inputOrigin, Content: *stored.inputBlocks}
		input.AcceptedAt = time.Unix(0, accepted).UTC()
		input.AppliedAt = item.OccurredAt()
		if finished != 0 {
			input.RootFinishedAt = time.Unix(0, finished).UTC()
		}
		out.Delivery = &input
	case transcript.ToolCall:
		if err := framevalue.DecodeValue(jsontext.Value(children), &out.Children, "children"); err != nil {
			return out, err
		}
	}
	return out, nil
}

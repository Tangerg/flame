package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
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
    (SELECT json_group_array(child.run_id ORDER BY child.created_at,child.run_id) FROM runs child WHERE child.spawned_by_item_id=h.item_id),
    CASE WHEN json_extract(h.payload,'$.kind')='compaction' THEN
        (SELECT prior.item_id FROM history_items prior JOIN runs prior_run ON prior_run.run_id=prior.run_id
         WHERE prior.session_id=h.session_id AND prior.seq<h.seq AND json_extract(prior.payload,'$.kind')!='reasoning'
           AND (prior.run_id=h.run_id OR (r.parent_run_id='' AND prior_run.parent_run_id=''))
         ORDER BY prior.seq DESC LIMIT 1) END,
    CASE WHEN json_array_length(r.unresolved_effects)>0 THEN
        (SELECT json_group_array(json(e.value)) FROM json_each(r.unresolved_effects) e
         JOIN tool_invocations ti ON ti.call_id=json_extract(e.value,'$.effectId')
         WHERE ti.item_id=h.item_id AND ti.run_id=h.run_id)
    ELSE '[]' END
    ` + storedTranscriptFrom + `
    JOIN sessions s ON s.id=h.session_id
    JOIN runs r ON r.run_id=h.run_id
    LEFT JOIN session_inputs i ON i.item_id=h.item_id AND i.run_id=h.run_id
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

func (t *TranscriptStore) WalkItems(ctx context.Context, f sessions.ItemFilter, after sessions.ItemPosition, limit int, visit func(sessions.ItemRecord) (bool, error)) error {
	return t.walkItems(ctx, visibleTranscriptColumns, f, after, limit, visit)
}

func (t *TranscriptStore) walkItems(ctx context.Context, columns string, f sessions.ItemFilter, after sessions.ItemPosition, limit int, visit func(sessions.ItemRecord) (bool, error)) error {
	query := itemRecordSQL(columns)
	var args []any
	if !f.SessionID.IsZero() {
		query += " AND h.session_id=? AND s.history_id=?"
		args = append(args, f.SessionID, f.HistoryID)
	}
	if f.Through > 0 {
		query += " AND h.seq<=?"
		args = append(args, f.Through)
	}
	if !f.ItemID.IsZero() {
		query += " AND h.item_id=?"
		args = append(args, f.ItemID)
	}
	if !f.RunID.IsZero() {
		if f.IncludeChildren {
			query += ` AND h.run_id IN (WITH RECURSIVE subtree(run_id) AS (
                SELECT ? UNION SELECT c.run_id FROM runs c JOIN subtree p ON c.parent_run_id=p.run_id
            ) SELECT run_id FROM subtree)`
		} else {
			query += " AND h.run_id=?"
		}
		args = append(args, f.RunID)
	} else if !f.IncludeChildren {
		query += " AND r.parent_run_id=''"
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
	if f.ResultSource != (tool.Ref{}) {
		// A fork copies history without executing a second invocation.
		query += " AND " + completedToolResult + " AND " + recordedToolSource + `=?
            AND coalesce(json_extract(h.payload,'$.tool.sourceFingerprint'),'')=?
            AND EXISTS (SELECT 1 FROM tool_invocations t WHERE t.item_id=h.item_id AND t.session_id=h.session_id AND t.state=?)`
		args = append(args, f.ResultSource.String(), f.Authority, runs.ToolInvocationCompleted)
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
	rows, err := t.db.connection(ctx).QueryContext(ctx, query+" LIMIT ?", append(args, limit)...)
	if err != nil {
		return fmt.Errorf("sqlite: read item window: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		row, err := readItemRecord(rows)
		if err != nil {
			return err
		}
		if more, err := visit(row); err != nil || !more {
			return err
		}
	}
	return rows.Err()
}

func readItemRecord(row scanRow) (sessions.ItemRecord, error) {
	var out sessions.ItemRecord
	var stored storedTranscriptRow
	var input sessions.InputRecord
	var accepted, finished int64
	var children, effects string
	values := []any{&out.Position.Ordinal, &out.Revision, &out.HistoryID, &out.Position.SettledAt}
	values = append(values, stored.fields()...)
	values = append(values, &stored.displayBody, &input.Sequence, &accepted, &finished, &input.Outcome, &input.DispatchRecorded, &input.ResponseRecorded, &children, &out.ThroughItemID, &effects)
	if err := row.Scan(values...); err != nil {
		return out, fmt.Errorf("sqlite: scan item record: %w", err)
	}
	item, err := stored.restore()
	if err != nil {
		return out, err
	}
	out.Item = item
	out.Position.ItemID = item.ID()
	switch body := item.Body().(type) {
	case transcript.UserMessageBody:
		if input.Sequence == 0 {
			return out, errors.New("sqlite: user item lacks its input admission")
		}
		input.RootRunID = item.RunID()
		input.ItemID = item.ID()
		input.Origin = body.Origin
		input.AcceptedAt = time.Unix(0, accepted).UTC()
		input.AppliedAt = item.OccurredAt()
		if finished != 0 {
			input.RootFinishedAt = time.Unix(0, finished).UTC()
		}
		out.Delivery = &input
		if input.ResponseRecorded || finished != 0 {
			out.Revision++
		}
	case transcript.ToolCallBody:
		if err := decodeStoredJSON([]byte(children), &out.Children); err != nil {
			return out, err
		}
		out.Effects, err = decodeUnresolvedEffects(effects)
		if err != nil {
			return out, err
		}
		if len(out.Effects) > 0 {
			out.EffectsAt = time.Unix(0, finished).UTC()
		}
		out.Revision += int64(len(out.Children) + len(out.Effects))
	}
	return out, nil
}

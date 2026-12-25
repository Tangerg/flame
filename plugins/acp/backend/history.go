package main

import (
	"cmp"
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"strings"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/plugins/acp/internal/wire"
	"github.com/Tangerg/frame/runtime/sqlite"
)

const (
	// A view reads the history as a whole, so it stays within a size that still
	// reads at once. One message cannot take all of it.
	maximumHistoryBytes = 1 << 20
	maximumMessageBytes = maximumHistoryBytes / 4
	maximumTitleBytes   = 2048
)

const historySchema = `CREATE TABLE IF NOT EXISTS session_entries (
	session TEXT NOT NULL, place INTEGER NOT NULL,
	entry TEXT NOT NULL CHECK(json_valid(entry)),
	tool TEXT GENERATED ALWAYS AS (json_extract(entry, '$.tool.id')) VIRTUAL,
	PRIMARY KEY (session, place), UNIQUE (session, tool)
) WITHOUT ROWID`

// entry keeps the agent's own ID of a message, which tells its chunks from
// those of the next one.
type entry struct {
	wire.Entry
	MessageID string `json:"messageId,omitempty"`
}

// observation is what an update adds to the history.
func observation(update acp.SessionUpdate) (entry, bool) {
	switch update := update.(type) {
	case *acp.UserMessageChunk:
		return messageChunk(wire.UserMessage, update.ContentChunk)
	case *acp.AgentMessageChunk:
		return messageChunk(wire.AgentMessage, update.ContentChunk)
	case *acp.AgentThoughtChunk:
		return messageChunk(wire.Thought, update.ContentChunk)
	case *acp.ToolCall:
		return toolEntry(acp.ToolCallUpdate{
			ToolCallID: update.ToolCallID, Title: acp.OptValue(update.Title), Kind: update.Kind,
			Status: update.Status, Locations: acp.OptValue(update.Locations),
		}), true
	case *acp.ToolCallUpdate:
		return toolEntry(*update), true
	default:
		return entry{}, false
	}
}

func messageChunk(kind string, chunk acp.ContentChunk) (entry, bool) {
	content, isText := chunk.Content.(*acp.TextContent)
	if !isText || content.Text == "" {
		return entry{}, false
	}
	message, _ := chunk.MessageID.Get()
	return entry{Entry: wire.Entry{Kind: kind, Text: content.Text}, MessageID: string(message)}, true
}

func toolEntry(call acp.ToolCallUpdate) entry {
	title, _ := call.Title.Get()
	kind, _ := call.Kind.Get()
	status, _ := call.Status.Get()
	locations, _ := call.Locations.Get()
	tool := &wire.Tool{
		ID: string(call.ToolCallID), Title: bounded(title, maximumTitleBytes),
		Kind: string(kind), Status: string(status),
	}
	paths := make(map[string]bool)
	for _, location := range locations {
		tool.Path = cmp.Or(tool.Path, location.Path)
		paths[location.Path] = true
	}
	tool.Others = max(0, len(paths)-1)
	return entry{Entry: wire.Entry{Kind: wire.ToolCall, Tool: tool}}
}

func (e entry) continues(last entry) bool {
	switch e.Kind {
	case wire.UserMessage, wire.AgentMessage, wire.Thought:
		return e.Kind == last.Kind && e.MessageID == last.MessageID
	default:
		return false
	}
}

// extend adds a later chunk of the same message, or what changed about the same
// tool call.
func (e *entry) extend(next entry) {
	if next.Tool == nil {
		text := bounded(next.Text, maximumMessageBytes-len(e.Text))
		e.Text += text
		e.Truncated = e.Truncated || next.Truncated || len(text) < len(next.Text)
		return
	}
	tool, change := e.Tool, next.Tool
	tool.Title = cmp.Or(change.Title, tool.Title)
	tool.Kind = cmp.Or(change.Kind, tool.Kind)
	tool.Status = cmp.Or(change.Status, tool.Status)
	tool.Answer = cmp.Or(change.Answer, tool.Answer)
	if change.Path != "" {
		tool.Path, tool.Others = change.Path, change.Others
	}
}

// record adds what was observed to a history. A tool call keeps one entry, and
// chunks make up one message until something else is recorded.
func (c *connector) record(ctx context.Context, session string, observed ...entry) error {
	db := c.db.Executor(ctx)
	grown := false
	for _, next := range observed {
		place, kept, err := c.placeOf(ctx, session, next)
		if err != nil {
			return err
		}
		if place == 0 {
			grown = true
			kept = entry{Entry: wire.Entry{Kind: next.Kind}, MessageID: next.MessageID}
			if next.Tool != nil {
				kept.Tool = &wire.Tool{ID: next.Tool.ID}
			}
		}
		kept.extend(next)
		encoded, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		if place == 0 {
			_, err = db.ExecContext(ctx, `INSERT INTO session_entries(session,place,entry)
				SELECT ?1,coalesce(max(place),0)+1,?2 FROM session_entries WHERE session=?1`, session, string(encoded))
		} else {
			_, err = db.ExecContext(ctx, `UPDATE session_entries SET entry=? WHERE session=? AND place=?`, string(encoded), session, place)
		}
		if err != nil {
			return err
		}
	}
	if !grown {
		return nil
	}
	_, err := db.ExecContext(ctx, `DELETE FROM session_entries WHERE session=?1 AND place < (
		SELECT min(place) FROM (
			SELECT place,sum(octet_length(entry)) OVER (ORDER BY place DESC) AS size
			FROM session_entries WHERE session=?1
		) WHERE size<=?2)`, session, maximumHistoryBytes)
	return err
}

// placeOf finds the entry that next belongs to, at place 0 if there is none.
func (c *connector) placeOf(ctx context.Context, session string, next entry) (int64, entry, error) {
	query, args := `SELECT place,entry FROM session_entries WHERE session=? ORDER BY place DESC LIMIT 1`, []any{session}
	if next.Tool != nil {
		query, args = `SELECT place,entry FROM session_entries WHERE session=? AND tool=?`, []any{session, next.Tool.ID}
	}
	var place int64
	var encoded []byte
	var kept entry
	err := c.db.Executor(ctx).QueryRowContext(ctx, query, args...).Scan(&place, &encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, entry{}, nil
	}
	if err != nil {
		return 0, entry{}, err
	}
	if err := json.Unmarshal(encoded, &kept); err != nil {
		return 0, entry{}, err
	}
	if next.Tool == nil && !next.continues(kept) {
		return 0, entry{}, nil
	}
	return place, kept, nil
}

func (c *connector) forgetHistory(ctx context.Context, session string) error {
	_, err := c.db.Executor(ctx).ExecContext(ctx, `DELETE FROM session_entries WHERE session=?`, session)
	return err
}

func (c *connector) history(ctx context.Context, session string) ([]wire.Event, error) {
	events := []wire.Event{}
	err := c.db.Read(ctx, func(reader sqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT place,entry FROM session_entries WHERE session=? ORDER BY place`, session)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var event wire.Event
			var encoded []byte
			if err := rows.Scan(&event.Place, &encoded); err != nil {
				return err
			}
			if err := json.Unmarshal(encoded, &event.Entry); err != nil {
				return err
			}
			events = append(events, event)
		}
		return rows.Err()
	})
	return events, err
}

func bounded(s string, size int) string {
	return strings.ToValidUTF8(s[:min(len(s), size)], "")
}

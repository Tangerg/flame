package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	"github.com/Tangerg/scope/core/chat"
)

var storedMessage = sqljson.New[chat.Message]("message")

type ConversationStore struct{ db *database }

func newConversationStore(db *database) *ConversationStore {
	return &ConversationStore{db: db}
}

const compacted = `json_extract(payload, '$.kind') = '` + string(transcript.Compaction) + `'`

// View selects only a root's summary. Deleting its Run deletes that item,
// so an earlier branch automatically sees the last summary it actually kept.
func (c *ConversationStore) View(ctx context.Context, sessionID identity.SessionID) (conversation.View, error) {
	if err := validateResource("read model context", sessionID); err != nil {
		return conversation.View{}, err
	}
	return scopedValue(ctx, c.db.read, func(ctx context.Context) (conversation.View, error) {
		var item transcriptItemPayload
		err := c.db.connection(ctx).QueryRowContext(ctx, `SELECT h.payload FROM history_items h
           JOIN runs r ON r.run_id = h.run_id
           WHERE h.session_id = ? AND r.parent_run_id IS NULL AND `+compacted+`
           ORDER BY h.seq DESC LIMIT 1`, sessionID).Scan(itemPayload.Into(&item))
		covered := 0
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return conversation.View{}, fmt.Errorf("persistence: read current summary: %w", err)
		default:
			if item.Compaction == nil {
				return conversation.View{}, errors.New("persistence: compaction item has no summary")
			}
			if err := item.Compaction.Validate(); err != nil {
				return conversation.View{}, err
			}
			covered = item.Compaction.CoveredMessages
		}
		recent, err := c.readRange(ctx, sessionID, covered, -1)
		if err != nil {
			return conversation.View{}, err
		}
		return conversation.View{Prefix: item.Compaction, Recent: recent}, nil
	})
}

// Read returns the original messages for history operations. A Run's
// watermark always refers to this sequence, even after compaction.
func (c *ConversationStore) Read(ctx context.Context, sessionID identity.SessionID) ([]chat.Message, error) {
	if err := validateResource("read conversation", sessionID); err != nil {
		return nil, err
	}
	return scopedValue(ctx, c.db.read, func(ctx context.Context) ([]chat.Message, error) {
		return c.readRange(ctx, sessionID, 0, -1)
	})
}

func (c *ConversationStore) readRange(ctx context.Context, sessionID identity.SessionID, offset, limit int) ([]chat.Message, error) {
	rows, err := c.db.connection(ctx).QueryContext(ctx, `SELECT seq, message FROM messages WHERE session_id = ? ORDER BY seq LIMIT ? OFFSET ?`, sessionID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("persistence: read messages: %w", err)
	}
	defer rows.Close()
	out := make([]chat.Message, 0)
	for rows.Next() {
		var seq int64
		var message chat.Message
		if err := rows.Scan(&seq, storedMessage.Into(&message)); err != nil {
			return nil, fmt.Errorf("persistence: read message row %d: %w", seq, err)
		}
		out = append(out, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("persistence: read messages: %w", err)
	}
	return out, nil
}

func (c *ConversationStore) Last(ctx context.Context, sessionID identity.SessionID) (chat.Message, bool, error) {
	if err := validateResource("read conversation", sessionID); err != nil {
		return chat.Message{}, false, err
	}
	return scopedPair(ctx, c.db.read, func(ctx context.Context) (chat.Message, bool, error) {
		var seq int64
		var message chat.Message
		err := c.db.connection(ctx).QueryRowContext(ctx, `SELECT seq, message FROM messages WHERE session_id = ? ORDER BY seq DESC LIMIT 1`, sessionID).Scan(&seq, storedMessage.Into(&message))
		if errors.Is(err, sql.ErrNoRows) {
			return chat.Message{}, false, nil
		}
		if err != nil {
			return chat.Message{}, false, fmt.Errorf("persistence: read newest message row %d: %w", seq, err)
		}
		return message, true, nil
	})
}

func (c *ConversationStore) Write(ctx context.Context, sessionID identity.SessionID, messages ...chat.Message) error {
	if err := validateResource("write conversation", sessionID); err != nil {
		return err
	}
	if len(messages) == 0 {
		return nil
	}
	if err := conversation.ValidateMessages(messages); err != nil {
		return err
	}
	return c.db.write(ctx, func(ctx context.Context) error {
		q := c.db.connection(ctx)
		for _, msg := range messages {
			if _, err := q.ExecContext(ctx, `INSERT INTO messages(session_id, message) VALUES (?, ?)`, sessionID, storedMessage.Of(msg)); err != nil {
				return fmt.Errorf("persistence: append message: %w", err)
			}
		}
		return nil
	})
}

func (c *ConversationStore) Truncate(ctx context.Context, sessionID identity.SessionID, keepN int) error {
	if err := validateResource("truncate conversation", sessionID); err != nil {
		return err
	}
	if keepN < 0 {
		return fmt.Errorf("persistence: truncate messages: keep count %d is negative", keepN)
	}
	return c.db.write(ctx, func(ctx context.Context) error {
		if _, err := c.db.connection(ctx).ExecContext(ctx, `DELETE FROM messages
		  WHERE session_id = ?
		    AND seq IN (
		      SELECT seq FROM messages WHERE session_id = ? ORDER BY seq LIMIT -1 OFFSET ?
		    )`, sessionID, sessionID, keepN); err != nil {
			return fmt.Errorf("persistence: truncate messages: %w", err)
		}
		return nil
	})
}

func (c *ConversationStore) Count(ctx context.Context, sessionID identity.SessionID) (int, error) {
	if err := validateResource("count conversation", sessionID); err != nil {
		return 0, err
	}
	return scopedValue(ctx, c.db.read, func(ctx context.Context) (int, error) {
		var n int
		if err := c.db.connection(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM messages WHERE session_id = ?`, sessionID).Scan(&n); err != nil {
			return 0, fmt.Errorf("persistence: count messages: %w", err)
		}
		return n, nil
	})
}

func (c *ConversationStore) Clear(ctx context.Context, sessionID identity.SessionID) error {
	if err := validateResource("clear conversation", sessionID); err != nil {
		return err
	}
	return c.db.write(ctx, func(ctx context.Context) error {
		if _, err := c.db.connection(ctx).ExecContext(ctx, `DELETE FROM messages WHERE session_id = ?`, sessionID); err != nil {
			return fmt.Errorf("persistence: clear messages: %w", err)
		}
		return nil
	})
}

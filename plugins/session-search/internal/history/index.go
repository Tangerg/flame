// Package history keeps an index of what was said in the Sessions of a Runtime.
// Runtime owns the messages. The index holds their words and their places, never
// their text, and can be built again at any time.
package history

import (
	"context"
	"crypto/sha256"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
	_ "modernc.org/sqlite"
)

var ErrUnknownMessage = errors.New("there is no such message")

var schema = []string{
	`CREATE TABLE IF NOT EXISTS sessions (
		id           TEXT PRIMARY KEY,
		history_id   TEXT NOT NULL,
		last_root    TEXT NOT NULL,
		title        TEXT NOT NULL,
		project_id   TEXT NOT NULL,
		workspace_id TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS messages (
		id         INTEGER PRIMARY KEY,
		session_id TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		ordinal    INTEGER NOT NULL,
		item_id    TEXT    NOT NULL,
		author     TEXT    NOT NULL,
		sent_at    INTEGER NOT NULL,
		UNIQUE (session_id, ordinal)
	)`,
	`CREATE VIRTUAL TABLE IF NOT EXISTS message_words
		USING fts5(visible, content='', contentless_delete=1, tokenize='unicode61 remove_diacritics 2')`,
	`CREATE TRIGGER IF NOT EXISTS forget_message_words AFTER DELETE ON messages
		BEGIN DELETE FROM message_words WHERE rowid=OLD.id; END`,
}

// Session is what the index knows of a Session. Its messages are complete
// through the root Run it names.
type Session struct {
	ID          string
	HistoryID   string
	LastRoot    string
	Title       string
	ProjectID   string
	WorkspaceID string
}

func (s Session) Key() protocol.SessionKey {
	return protocol.SessionKey{SessionID: s.ID, HistoryID: s.HistoryID}
}

type Message struct {
	ItemID  string
	Ordinal int64
	Author  protocol.ItemKind
	SentAt  time.Time
}

// Said pairs a message with the text searchable in an excerpt.
type Said struct {
	Message
	VisibleText string
}

// Index opens its database without Frame's wrapper, whose statements can't use
// the full-text module.
type Index struct{ db *sql.DB }

// Open names the file after its layout. A release with another layout starts a
// new index and removes the one it replaces.
func Open(ctx context.Context, directory string) (_ *Index, err error) {
	name := fmt.Sprintf("index-%.6x.db", sha256.Sum256([]byte(strings.Join(schema, ";"))))
	files, err := filepath.Glob(filepath.Join(directory, "index-*.db*"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if !strings.HasPrefix(filepath.Base(file), name) {
			if err := os.Remove(file); err != nil {
				return nil, err
			}
		}
	}
	db, err := sql.Open("sqlite", "file:"+url.PathEscape(filepath.ToSlash(filepath.Join(directory, name)))+
		"?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	index := &Index{db: db}
	defer func() {
		if err != nil {
			err = errors.Join(err, index.Close())
		}
	}()
	return index, index.write(ctx, func(tx *sql.Tx) error {
		for _, statement := range schema {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("history: create the index: %w", err)
			}
		}
		return nil
	})
}

func (x *Index) Close() error { return x.db.Close() }

func (x *Index) write(ctx context.Context, apply func(*sql.Tx) error) error {
	tx, err := x.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := apply(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

// Session returns what the index has of a Session and the ordinal of its newest
// message. An unknown Session is empty.
func (x *Index) Session(ctx context.Context, id string) (session Session, newest int64, err error) {
	err = x.db.QueryRowContext(ctx, `SELECT id, history_id, last_root, title, project_id, workspace_id,
			(SELECT COALESCE(max(ordinal), 0) FROM messages WHERE session_id=sessions.id)
		FROM sessions WHERE id=?`, id).
		Scan(&session.ID, &session.HistoryID, &session.LastRoot, &session.Title, &session.ProjectID, &session.WorkspaceID, &newest)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, 0, nil
	}
	return session, newest, err
}

// Keep adds what was said to a Session. Another history takes the place of the
// one before, so its messages have to be complete.
func (x *Index) Keep(ctx context.Context, session Session, said []Said) error {
	return x.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id=? AND history_id<>?`, session.ID, session.HistoryID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions(id, history_id, last_root, title, project_id, workspace_id) VALUES(?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET last_root=excluded.last_root, title=excluded.title,
				project_id=excluded.project_id, workspace_id=excluded.workspace_id`,
			session.ID, session.HistoryID, session.LastRoot, session.Title, session.ProjectID, session.WorkspaceID); err != nil {
			return err
		}
		for _, message := range said {
			added, err := tx.ExecContext(ctx, `INSERT INTO messages(session_id, ordinal, item_id, author, sent_at) VALUES(?,?,?,?,?)`,
				session.ID, message.Ordinal, message.ItemID, message.Author, message.SentAt.UnixMicro())
			if err != nil {
				return err
			}
			id, err := added.LastInsertId()
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO message_words(rowid, visible) VALUES(?,?)`, id, apart(message.VisibleText)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (x *Index) Forget(ctx context.Context, id string) error {
	_, err := x.db.ExecContext(ctx, `DELETE FROM sessions WHERE id=?`, id)
	return err
}

// Retain forgets every Session that is not one of ids.
func (x *Index) Retain(ctx context.Context, ids []string) error {
	list, err := json.Marshal(ids, json.FormatNilSliceAsNull(false))
	if err != nil {
		return err
	}
	_, err = x.db.ExecContext(ctx, `DELETE FROM sessions WHERE id NOT IN (SELECT value FROM json_each(?))`, string(list))
	return err
}

// Near returns up to count messages on each side of the one with itemID, which
// comes first in from. Without an itemID it is the newest one.
func (x *Index) Near(ctx context.Context, sessionID, itemID string, count int) (session Session, before, from []Message, err error) {
	session, ordinal, err := x.Session(ctx, sessionID)
	if err != nil {
		return session, nil, nil, err
	}
	if itemID != "" {
		err = x.db.QueryRowContext(ctx, `SELECT ordinal FROM messages WHERE session_id=? AND item_id=?`, sessionID, itemID).Scan(&ordinal)
	}
	if ordinal == 0 || errors.Is(err, sql.ErrNoRows) {
		return session, nil, nil, ErrUnknownMessage
	}
	if err != nil {
		return session, nil, nil, err
	}
	before, err = x.messages(ctx, `WHERE session_id=? AND ordinal<? ORDER BY ordinal DESC LIMIT ?`, sessionID, ordinal, count)
	if err != nil {
		return session, nil, nil, err
	}
	from, err = x.messages(ctx, `WHERE session_id=? AND ordinal>=? ORDER BY ordinal LIMIT ?`, sessionID, ordinal, count+1)
	return session, before, from, err
}

func (x *Index) messages(ctx context.Context, selection string, arguments ...any) ([]Message, error) {
	rows, err := x.db.QueryContext(ctx, `SELECT item_id, ordinal, author, sent_at FROM messages `+selection, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var messages []Message
	for rows.Next() {
		var message Message
		var sent int64
		if err := rows.Scan(&message.ItemID, &message.Ordinal, &message.Author, &sent); err != nil {
			return nil, err
		}
		message.SentAt = time.UnixMicro(sent).UTC()
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

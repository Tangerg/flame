package main

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/acp/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/frame/runtime/sqlite"
)

const sessionSchema = `CREATE TABLE IF NOT EXISTS native_sessions (
	origin TEXT NOT NULL CHECK(json_valid(origin)), authority TEXT NOT NULL,
	history TEXT NOT NULL CHECK(json_valid(history)),
	id TEXT GENERATED ALWAYS AS (json_extract(origin, '$.id')) VIRTUAL NOT NULL UNIQUE
)`

type nativeSession struct {
	wire.Session
	authority string
}

func sessionID(machine, profile, native string) string {
	return identity.DigestStrings(machine, profile, native).String()
}

func emptySession(machine, native, cwd string, link *agentLink) nativeSession {
	origin := wire.SessionOrigin{
		ID: sessionID(machine, link.program.ID, native), Machine: machine, Agent: link.name,
		AgentID: link.program.ID, NativeID: native, CWD: cwd,
	}
	history := wire.SessionHistory{Events: []wire.Event{}, Permissions: []wire.PermissionRequest{}}
	return nativeSession{Session: wire.Session{SessionOrigin: origin, SessionHistory: history}, authority: link.program.authority}
}

func (c *connector) findSession(ctx context.Context, id string) (nativeSession, error) {
	var value nativeSession
	err := c.db.Read(ctx, func(reader sqlite.Reader) error {
		var origin, history []byte
		if err := reader.QueryRowContext(ctx, `SELECT origin,authority,history FROM native_sessions WHERE id=?`, id).Scan(&origin, &value.authority, &history); err != nil {
			return err
		}
		if err := json.Unmarshal(origin, &value.SessionOrigin); err != nil {
			return err
		}
		return json.Unmarshal(history, &value.SessionHistory)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nativeSession{}, nil
	}
	return value, err
}

func (c *connector) stored(ctx context.Context, id string) (nativeSession, error) {
	value, err := c.findSession(ctx, id)
	if err == nil && value.ID == "" {
		return nativeSession{}, refuse("native session is not registered")
	}
	return value, err
}

func (c *connector) registerSession(ctx context.Context, value nativeSession) error {
	origin, err := json.Marshal(value.SessionOrigin)
	if err != nil {
		return err
	}
	history, err := json.Marshal(value.SessionHistory)
	if err != nil {
		return err
	}
	_, err = c.db.Executor(ctx).ExecContext(ctx, `INSERT INTO native_sessions(origin,authority,history) VALUES(?,?,?)`, string(origin), value.authority, string(history))
	return err
}

func (c *connector) saveHistory(ctx context.Context, value nativeSession) error {
	history, err := json.Marshal(value.SessionHistory)
	if err != nil {
		return err
	}
	_, err = c.db.Executor(ctx).ExecContext(ctx, `UPDATE native_sessions SET history=? WHERE id=?`, string(history), value.ID)
	return err
}

func (c *connector) change(ctx context.Context, id string, apply func(*nativeSession)) error {
	err := c.db.RunInTx(ctx, func(tx context.Context) error {
		value, err := c.stored(tx, id)
		if err != nil {
			return err
		}
		apply(&value)
		return c.saveHistory(tx, value)
	})
	if err == nil {
		c.announce()
	}
	return err
}

type refusal struct{ text string }

func (e refusal) Error() string   { return e.text }
func refuse(message string) error { return refusal{text: message} }

func classify(err error) (string, bool) {
	if _, known := errors.AsType[refusal](err); known {
		return "native_session_unavailable", true
	}
	return "", false
}

func observedFailure(err error) error {
	return fmt.Errorf("acp: native session observation failed: %w", err)
}

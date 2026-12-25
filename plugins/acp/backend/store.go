package main

import (
	"cmp"
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/plugins/acp/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/frame/runtime/sqlite"
)

const sessionSchema = `CREATE TABLE IF NOT EXISTS native_sessions (
	origin TEXT NOT NULL CHECK(json_valid(origin)), authority TEXT NOT NULL,
	state TEXT NOT NULL CHECK(json_valid(state)),
	id TEXT GENERATED ALWAYS AS (json_extract(origin, '$.id')) VIRTUAL NOT NULL UNIQUE
)`

const selectSessions = `SELECT origin,authority,state FROM native_sessions`

type nativeSession struct {
	wire.SessionOrigin
	wire.SessionState
	authority string
}

func sessionID(machine, profile, native string) string {
	return identity.DigestStrings(machine, profile, native).String()
}

func newSession(machine, native, cwd string, link *agentLink) nativeSession {
	return nativeSession{
		SessionOrigin: wire.SessionOrigin{
			ID: sessionID(machine, link.program.ID, native), Machine: machine, Agent: link.name,
			AgentID: link.program.ID, NativeID: native, CWD: cwd,
		},
		SessionState: wire.SessionState{UpdatedAt: time.Now()},
		authority:    link.program.authority,
	}
}

// titleFrom names a session after a message until its agent does.
func titleFrom(message string) string {
	const size = 200
	line, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	if short := bounded(line, size); len(short) < len(line) {
		return short + "…"
	}
	return line
}

func scanSession(scan func(...any) error) (nativeSession, error) {
	var value nativeSession
	var origin, state []byte
	if err := scan(&origin, &value.authority, &state); err != nil {
		return value, err
	}
	return value, errors.Join(json.Unmarshal(origin, &value.SessionOrigin), json.Unmarshal(state, &value.SessionState))
}

func (c *connector) findSession(ctx context.Context, id string) (nativeSession, error) {
	var value nativeSession
	err := c.db.Read(ctx, func(reader sqlite.Reader) error {
		var err error
		value, err = scanSession(reader.QueryRowContext(ctx, selectSessions+` WHERE id=?`, id).Scan)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nativeSession{}, nil
	}
	return value, err
}

func (c *connector) stored(ctx context.Context, id string) (nativeSession, error) {
	value, err := c.findSession(ctx, id)
	if err == nil && value.ID == "" {
		return nativeSession{}, refuse(sessionUnavailable, "native session is not registered")
	}
	return value, err
}

func (c *connector) latestSessions(ctx context.Context) ([]nativeSession, error) {
	var values []nativeSession
	err := c.db.Read(ctx, func(reader sqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, selectSessions)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			value, err := scanSession(rows.Scan)
			if err != nil {
				return err
			}
			values = append(values, value)
		}
		return rows.Err()
	})
	slices.SortFunc(values, func(a, b nativeSession) int {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.ID, b.ID))
	})
	return values, err
}

func (c *connector) registerSession(ctx context.Context, value nativeSession) error {
	origin, err := json.Marshal(value.SessionOrigin)
	if err != nil {
		return err
	}
	state, err := json.Marshal(value.SessionState)
	if err != nil {
		return err
	}
	_, err = c.db.Executor(ctx).ExecContext(ctx, `INSERT INTO native_sessions(origin,authority,state) VALUES(?,?,?)`, string(origin), value.authority, string(state))
	return err
}

func (c *connector) saveState(ctx context.Context, value nativeSession) error {
	state, err := json.Marshal(value.SessionState)
	if err != nil {
		return err
	}
	_, err = c.db.Executor(ctx).ExecContext(ctx, `UPDATE native_sessions SET state=? WHERE id=?`, string(state), value.ID)
	return err
}

// change advances a session outside of a command. Its history gets what apply
// returns.
func (c *connector) change(ctx context.Context, id string, apply func(*nativeSession) []entry) error {
	return c.db.RunInTx(ctx, func(tx context.Context) error {
		value, err := c.stored(tx, id)
		if err != nil {
			return err
		}
		observed := apply(&value)
		if err := c.saveState(tx, value); err != nil {
			return err
		}
		return c.record(tx, id, observed...)
	})
}

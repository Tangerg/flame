package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/duration"

	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

var entriesSchema = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS entries(
 name TEXT PRIMARY KEY, revision TEXT NOT NULL, grant TEXT NOT NULL,
 enabled INTEGER NOT NULL CHECK(enabled IN (0,1)), description TEXT NOT NULL,
 handshake_ms INTEGER NOT NULL CHECK(handshake_ms BETWEEN 1 AND %d)
)`, duration.MaxMilliseconds)

const attemptsSchema = `CREATE TABLE IF NOT EXISTS attempts(
 id TEXT PRIMARY KEY, name TEXT NOT NULL, epoch TEXT NOT NULL,
 status TEXT NOT NULL, started INTEGER NOT NULL, finished INTEGER,
 CHECK(finished IS NULL OR finished>=started),
 CHECK((status='` + string(mcpconnector.Pending) + `' AND finished IS NULL) OR
 (status IN ('` + string(mcpconnector.Unconfirmed) + `','` + string(mcpconnector.Succeeded) + `','` + string(mcpconnector.Failed) + `','` + string(mcpconnector.Canceled) + `','` + string(mcpconnector.Denied) + `','` + string(mcpconnector.Expired) + `') AND finished IS NOT NULL))
)`

type catalog struct {
	db  framesqlite.Database
	now func() time.Time
}

func (c catalog) list(ctx context.Context, selector mcpconnector.Selector) (mcpconnector.Directory, error) {
	directory := mcpconnector.Directory{Entries: []mcpconnector.Entry{}}
	err := c.db.Read(ctx, func(reader framesqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT name,revision,grant,enabled,description,handshake_ms FROM entries WHERE ?='' OR name=? ORDER BY name`, selector.Name, selector.Name)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var entry mcpconnector.Entry
			if err := rows.Scan(&entry.Name, &entry.Revision, &entry.LaunchGrant, &entry.Enabled, &entry.Description, &entry.HandshakeMS); err != nil {
				return err
			}
			directory.Entries = append(directory.Entries, entry)
		}
		return rows.Err()
	})
	return directory, err
}

func (c catalog) prepareChange(ctx context.Context, change mcpconnector.Change) (pluginstorage.CommandPlan[mcpconnector.Decision], error) {
	if !change.Valid() {
		return pluginstorage.NewCommandPlan(mcpconnector.Conflict, nil)
	}
	var revision, grant string
	err := c.db.Executor(ctx).QueryRowContext(ctx, `SELECT revision,grant FROM entries WHERE name=?`, change.Name).Scan(&revision, &grant)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return pluginstorage.CommandPlan[mcpconnector.Decision]{}, err
	}
	if revision != change.Expected {
		return pluginstorage.NewCommandPlan(mcpconnector.Conflict, nil)
	}
	if change.Replacement == nil {
		var pending bool
		if err := c.db.Executor(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM attempts WHERE name=? AND status=?)`, change.Name, mcpconnector.Pending).Scan(&pending); err != nil {
			return pluginstorage.CommandPlan[mcpconnector.Decision]{}, err
		}
		if pending {
			return pluginstorage.NewCommandPlan(mcpconnector.Busy, nil)
		}
		return pluginstorage.NewCommandPlan(mcpconnector.Removed(c.now()), func(ctx context.Context) error {
			_, err := c.db.Executor(ctx).ExecContext(ctx, `DELETE FROM entries WHERE name=?`, change.Name)
			return err
		})
	}
	settings := *change.Replacement
	revision = rand.Text()
	return pluginstorage.NewCommandPlan(mcpconnector.Saved(revision), func(ctx context.Context) error {
		if _, err := c.db.Executor(ctx).ExecContext(ctx, `INSERT INTO entries VALUES(?,?,?,?,?,?) ON CONFLICT(name) DO UPDATE SET revision=excluded.revision,grant=excluded.grant, enabled=excluded.enabled, description=excluded.description, handshake_ms=excluded.handshake_ms`, change.Name, revision, settings.LaunchGrant, settings.Enabled, settings.Description, settings.HandshakeMS); err != nil {
			return err
		}
		if !settings.Enabled || grant != settings.LaunchGrant {
			return c.cancelPending(ctx, change.Name, c.now())
		}
		return nil
	})
}

func (c catalog) cancelPending(ctx context.Context, name string, finished time.Time) error {
	_, err := c.db.Executor(ctx).ExecContext(ctx, `UPDATE attempts SET status=?,finished=? WHERE name=? AND status=?`, mcpconnector.Canceled, finished.UnixNano(), name, mcpconnector.Pending)
	return err
}

func (c catalog) prepareStart(ctx context.Context, start mcpconnector.Start) (pluginstorage.CommandPlan[mcpconnector.StartDecision], error) {
	if start.Epoch == "" || start.AttemptID == "" {
		return pluginstorage.NewCommandPlan(mcpconnector.StartUnavailable, nil)
	}
	var enabled bool
	err := c.db.Executor(ctx).QueryRowContext(ctx, `SELECT enabled FROM entries WHERE name=? AND grant=?`, start.Name, start.Grant).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !enabled {
		return pluginstorage.NewCommandPlan(mcpconnector.StartUnavailable, nil)
	}
	if err != nil {
		return pluginstorage.CommandPlan[mcpconnector.StartDecision]{}, err
	}
	now := c.now()
	var active string
	err = c.db.Executor(ctx).QueryRowContext(ctx, `SELECT id FROM attempts WHERE name=? AND status=?`, start.Name, mcpconnector.Pending).Scan(&active)
	if err == nil {
		return pluginstorage.NewCommandPlan(mcpconnector.InProgress(active), nil)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return pluginstorage.CommandPlan[mcpconnector.StartDecision]{}, err
	}
	return pluginstorage.NewCommandPlan(mcpconnector.Started(now), func(ctx context.Context) error {
		connection := c.db.Executor(ctx)
		if _, err := connection.ExecContext(ctx, `DELETE FROM attempts WHERE finished<=?`, now.Add(-mcpconnector.AttemptRetentionSeconds*time.Second).UnixNano()); err != nil {
			return err
		}
		_, err := connection.ExecContext(ctx, `INSERT INTO attempts(id,name,epoch,status,started) VALUES(?,?,?,?,?)`, start.AttemptID, start.Name, start.Epoch, mcpconnector.Pending, now.UnixNano())
		return err
	})
}

func (c catalog) prepareFinish(ctx context.Context, completion mcpconnector.Completion) (pluginstorage.CommandPlan[mcpconnector.Decision], error) {
	if completion.Status != mcpconnector.Succeeded && completion.Status != mcpconnector.Failed && completion.Status != mcpconnector.Canceled && completion.Status != mcpconnector.Expired && completion.Status != mcpconnector.Denied {
		return pluginstorage.NewCommandPlan(mcpconnector.Conflict, nil)
	}
	var pending bool
	if err := c.db.Executor(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM attempts WHERE id=? AND epoch=? AND status=?)`, completion.ID, completion.Epoch, mcpconnector.Pending).Scan(&pending); err != nil {
		return pluginstorage.CommandPlan[mcpconnector.Decision]{}, err
	}
	if !pending {
		return pluginstorage.NewCommandPlan(mcpconnector.Conflict, nil)
	}
	finished := c.now().UnixNano()
	return pluginstorage.NewCommandPlan(mcpconnector.Applied, func(ctx context.Context) error {
		_, err := c.db.Executor(ctx).ExecContext(ctx, `UPDATE attempts SET status=?,finished=? WHERE id=?`, completion.Status, finished, completion.ID)
		return err
	})
}

func (c catalog) get(ctx context.Context, request mcpconnector.Request) (mcpconnector.AttemptResult, error) {
	var attempt mcpconnector.Attempt
	var epoch string
	var started int64
	var finished sql.NullInt64
	err := c.db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT id,name,epoch,status,started,finished FROM attempts WHERE id=? AND (finished IS NULL OR finished>?)`, request.ID, c.now().Add(-mcpconnector.AttemptRetentionSeconds*time.Second).UnixNano()).Scan(&attempt.ID, &attempt.Name, &epoch, &attempt.Status, &started, &finished)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return mcpconnector.AttemptResult{}, nil
	}
	if err != nil {
		return mcpconnector.AttemptResult{}, err
	}
	attempt.StartedAt = time.Unix(0, started).UTC().Format(time.RFC3339Nano)
	if finished.Valid {
		attempt.FinishedAt = time.Unix(0, finished.Int64).UTC().Format(time.RFC3339Nano)
	}
	if attempt.Status == mcpconnector.Pending && epoch != request.Epoch {
		return mcpconnector.AttemptResult{}, nil
	}
	return mcpconnector.AttemptResult{Attempt: &attempt}, nil
}

func (c catalog) prepareRecovery(_ context.Context, recovery mcpconnector.Recovery) (pluginstorage.CommandPlan[mcpconnector.Decision], error) {
	if recovery.Epoch == "" {
		return pluginstorage.NewCommandPlan(mcpconnector.Conflict, nil)
	}
	finished := c.now().UnixNano()
	return pluginstorage.NewCommandPlan(mcpconnector.Applied, func(ctx context.Context) error {
		_, err := c.db.Executor(ctx).ExecContext(ctx, `UPDATE attempts SET status=?,finished=? WHERE epoch<>? AND status=?`, mcpconnector.Unconfirmed, finished, recovery.Epoch, mcpconnector.Pending)
		return err
	})
}

package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/plugins/methods/internal/wire"
	"github.com/Tangerg/frame/sdk/go/sqlite"
)

var methodSchema = fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS method_versions (
	project TEXT NOT NULL,
	value TEXT NOT NULL CHECK (json_valid(value)),
	id TEXT GENERATED ALWAYS AS (json_extract(value, '$.id')) VIRTUAL NOT NULL,
	UNIQUE(project,id)
);
CREATE TABLE IF NOT EXISTS method_executions (
	value TEXT NOT NULL CHECK (json_valid(value)),
	id TEXT GENERATED ALWAYS AS (json_extract(value, '$.id')) VIRTUAL NOT NULL UNIQUE,
	project TEXT GENERATED ALWAYS AS (json_extract(value, '$.projectId')) VIRTUAL NOT NULL,
	state TEXT GENERATED ALWAYS AS (json_extract(value, '$.state')) STORED NOT NULL,
	revision INTEGER GENERATED ALWAYS AS (json_extract(value, '$.revision')) VIRTUAL NOT NULL,
	reserved_workspace TEXT GENERATED ALWAYS AS (
		CASE WHEN state NOT IN ('%s','%s') THEN json_extract(value, '$.workspace') END
	) VIRTUAL UNIQUE
);
CREATE INDEX IF NOT EXISTS method_project ON method_executions(project);`, wire.Approved, wire.Blocked)

type record struct {
	wire.Execution
	Namespace string `json:"namespace"`
	Before    string `json:"before"`
	Revision  int64  `json:"revision"`
}

type store struct{ db sqlite.Database }

func methodDigest(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

const recentExecutionLimit = 24

func (s store) board(ctx context.Context, input wire.ProjectInput) (wire.Board, error) {
	project, err := identity.ParseProject(input.ProjectID)
	if err != nil {
		return wire.Board{}, refuse("select a project")
	}
	var board wire.Board
	err = s.db.Read(ctx, func(reader sqlite.Reader) error {
		latest, err := scanRecord[*wire.Version](reader.QueryRowContext(ctx, `SELECT value FROM method_versions WHERE project=? ORDER BY rowid DESC LIMIT 1`, project))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		rows, err := reader.QueryContext(ctx, `SELECT value FROM method_executions WHERE project=? ORDER BY rowid DESC LIMIT ?`, project, recentExecutionLimit)
		if err != nil {
			return err
		}
		defer rows.Close()
		board.Latest = latest
		board.Executions = []wire.Execution{}
		for rows.Next() {
			work, err := scanRecord[record](rows)
			if err != nil {
				return err
			}
			work.Patch = ""
			board.Executions = append(board.Executions, work.Execution)
		}
		return rows.Err()
	})
	return board, err
}

func (s store) version(ctx context.Context, project, id string) (*wire.Version, error) {
	var version *wire.Version
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		var err error
		version, err = scanRecord[*wire.Version](reader.QueryRowContext(ctx, `SELECT value FROM method_versions WHERE project=? AND id=?`, project, id))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, refuse("the method version is unavailable in this project")
	}
	return version, err
}

func scanRecord[T any](row interface{ Scan(...any) error }) (T, error) {
	var value T
	var raw []byte
	if err := row.Scan(&raw); err != nil {
		return value, err
	}
	err := json.Unmarshal(raw, &value)
	return value, err
}

func (s store) putVersion(ctx context.Context, project string, version wire.Version) error {
	raw, err := json.Marshal(version)
	if err != nil {
		return err
	}
	_, err = s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO method_versions(project,value) VALUES(?,?)`, project, string(raw))
	return err
}

func (s store) worktreeReserved(ctx context.Context, workspace string) (bool, error) {
	var found bool
	err := s.db.Executor(ctx).QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM method_executions WHERE reserved_workspace=?)`, workspace).Scan(&found)
	return found, err
}

func (s store) putExecution(ctx context.Context, work record) error {
	raw, err := json.Marshal(work)
	if err != nil {
		return err
	}
	_, err = s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO method_executions(value) VALUES(?)`, string(raw))
	return err
}

func (s store) execution(ctx context.Context, project, id string) (record, error) {
	var work record
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		var err error
		work, err = scanRecord[record](reader.QueryRowContext(ctx, `SELECT value FROM method_executions WHERE project=? AND id=?`, project, id))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return record{}, refuse("the method execution is unavailable in this project")
	}
	return work, err
}

func (s store) pendingExecutions(ctx context.Context) ([]record, error) {
	var pending []record
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT value FROM method_executions WHERE state IN (?,?,?) ORDER BY rowid`, wire.Queued, wire.Changing, wire.Reviewing)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			work, err := scanRecord[record](rows)
			if err != nil {
				return err
			}
			pending = append(pending, work)
		}
		return rows.Err()
	})
	return pending, err
}

func (s store) update(ctx context.Context, work record) error {
	expected := work.Revision
	work.Revision++
	raw, err := json.Marshal(work)
	if err != nil {
		return err
	}
	return s.db.RunInTx(ctx, func(tx context.Context) error {
		result, err := s.db.Executor(tx).ExecContext(tx, `UPDATE method_executions SET value=?
			WHERE id=? AND project=? AND revision=?`, string(raw), work.ID, work.ProjectID, expected)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err == nil && count != 1 {
			return refuse("the method execution changed")
		}
		return err
	})
}

type rejection string

func (r rejection) Error() string { return string(r) }

func refuse(message string) error { return rejection(message) }

func classify(err error) (string, bool) {
	_, known := errors.AsType[rejection](err)
	return "method_refused", known
}

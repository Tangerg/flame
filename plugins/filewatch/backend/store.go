package main

import (
	"bytes"
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"

	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
)

const (
	maxPending = 32
	maxEvents  = 256
)

var errStored = errors.New("filewatch: invalid private data")

const configurationTable = "configuration"

type store struct {
	db       sqlite.Database
	settings *pluginstorage.Snapshot[filewatch.Snapshot]
}

func openStore(ctx context.Context, path string) (*store, error) {
	db, err := sqlite.OpenSchema(ctx, path, []string{
		pluginstorage.CommandsSchema,
		pluginstorage.SnapshotSchema(configurationTable),
		pluginstorage.RuntimeTargetSchema,
		`CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY,
			generation TEXT NOT NULL,
			sequence INTEGER NOT NULL CHECK(sequence > 0),
			command_scope TEXT NOT NULL CHECK(command_scope <> ''),
			capture TEXT NOT NULL CHECK(json_valid(capture)),
			admitted_session_id TEXT CHECK(admitted_session_id <> ''),
            admitted_run_id TEXT CHECK(admitted_run_id <> ''),
            CHECK ((admitted_run_id IS NULL)=(admitted_session_id IS NULL)),
			UNIQUE(generation, sequence)
		)`,
		`CREATE TRIGGER IF NOT EXISTS immutable_capture BEFORE UPDATE OF id,generation,sequence,command_scope,capture ON events BEGIN SELECT RAISE(ABORT,'observation capture is immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS immutable_admitted_run BEFORE UPDATE OF admitted_run_id,admitted_session_id ON events
			WHEN OLD.admitted_run_id IS NOT NULL AND (NEW.admitted_run_id IS NOT OLD.admitted_run_id OR NEW.admitted_session_id IS NOT OLD.admitted_session_id)
			BEGIN SELECT RAISE(ABORT,'admitted Run is immutable'); END`,
	})
	if err != nil {
		return nil, err
	}
	settings, err := pluginstorage.OpenSnapshot(ctx, db, configurationTable, filewatch.Initial().Snapshot())
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	s := &store{db: db, settings: settings}
	if _, err := s.configuration(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return s, nil
}

func (s *store) configuration(ctx context.Context) (filewatch.Configuration, error) {
	snapshot, err := s.settings.Read(ctx)
	if err != nil {
		return filewatch.Configuration{}, errors.Join(errStored, err)
	}
	value, err := filewatch.Restore(snapshot)
	if err != nil {
		return filewatch.Configuration{}, errors.Join(errStored, err)
	}
	return value, nil
}

func (s *store) prepareConfiguration(ctx context.Context, expected int64, draft *filewatch.Draft) (pluginstorage.CommandPlan[filewatch.Snapshot], error) {
	current, err := s.configuration(ctx)
	if err != nil {
		return pluginstorage.CommandPlan[filewatch.Snapshot]{}, err
	}
	next, err := current.Replace(expected, draft)
	if err != nil {
		return pluginstorage.CommandPlan[filewatch.Snapshot]{}, err
	}
	return pluginstorage.Replace(s.settings, next.Snapshot(), next.Snapshot())
}

func (s *store) capture(ctx context.Context, observation filewatch.Observation, scope string) (bool, error) {
	capture := observation.Capture()
	encoded, err := json.Marshal(capture, json.Deterministic(true))
	if err != nil {
		return false, err
	}
	var inserted bool
	err = s.db.RunInTx(ctx, func(ctx context.Context) error {
		connection := s.db.Executor(ctx)
		var previous, priorScope string
		err := connection.QueryRowContext(ctx, `SELECT capture,command_scope FROM events WHERE generation=? AND sequence=?`, capture.Generation, capture.Sequence).Scan(&previous, &priorScope)
		if err == nil {
			if priorScope != scope || previous != string(encoded) {
				return errStored
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		current, err := s.configuration(ctx)
		if err != nil {
			return err
		}
		if current.Revision() != capture.Revision {
			return filewatch.ErrRevision
		}
		definition, err := json.Marshal(current.Snapshot().Trigger, json.Deterministic(true))
		if err != nil {
			return err
		}
		captured, err := json.Marshal(capture.Trigger, json.Deterministic(true))
		if err != nil {
			return err
		}
		if !bytes.Equal(definition, captured) {
			return errStored
		}
		var pending int
		if err := connection.QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE admitted_run_id IS NULL`).Scan(&pending); err != nil {
			return err
		}
		if pending >= maxPending {
			return filewatch.ErrCapacity
		}
		if _, err := connection.ExecContext(ctx, `DELETE FROM events WHERE rowid IN (
			SELECT rowid FROM events WHERE admitted_run_id IS NOT NULL
			ORDER BY rowid LIMIT (SELECT max(0, count(*) - ?) FROM events)
		)`, maxEvents-1); err != nil {
			return err
		}
		_, err = connection.ExecContext(ctx, `INSERT INTO events(id,generation,sequence,capture,command_scope) VALUES(?,?,?,?,?)`, capture.Invocation.ID, capture.Generation, capture.Sequence, string(encoded), scope)
		inserted = err == nil
		return err
	})
	return inserted, err
}

func (s *store) pending(ctx context.Context) ([]retainedObservation, error) {
	result := make([]retainedObservation, 0)
	err := s.visitEvents(ctx, pendingEvents, func(retained retainedObservation) {
		result = append(result, retained)
	})
	return result, err
}

func (s *store) headers(ctx context.Context) ([]filewatch.Header, error) {
	result := make([]filewatch.Header, 0)
	err := s.visitEvents(ctx, recentEvents, func(retained retainedObservation) {
		result = append(result, retained.event().Header())
	})
	return result, err
}

func (s *store) event(ctx context.Context, id string) (filewatch.Event, error) {
	var retained retainedObservation
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		var err error
		retained, err = scanObservation(reader.QueryRowContext(ctx, `SELECT `+observationColumns+` FROM events WHERE id = ?`, id).Scan)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return filewatch.Event{}, filewatch.ErrNotFound
	}
	if err != nil {
		return filewatch.Event{}, err
	}
	return retained.event(), nil
}

type eventSelection struct {
	query string
	limit int
}

const observationColumns = `id, generation, sequence, capture,command_scope, admitted_session_id,admitted_run_id`

var (
	pendingEvents = eventSelection{`SELECT ` + observationColumns + ` FROM events WHERE admitted_run_id IS NULL ORDER BY rowid LIMIT ?`, maxPending}
	recentEvents  = eventSelection{`SELECT ` + observationColumns + ` FROM events ORDER BY rowid DESC LIMIT ?`, maxEvents}
)

func (s *store) visitEvents(ctx context.Context, selection eventSelection, visit func(retainedObservation)) error {
	limit := selection.limit
	return s.db.Read(ctx, func(reader sqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, selection.query, limit+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		count := 0
		for rows.Next() {
			retained, err := scanObservation(rows.Scan)
			if err != nil {
				return err
			}
			count++
			if count > limit {
				return errStored
			}
			visit(retained)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return nil
	})
}

type retainedObservation struct {
	scope       string
	observation filewatch.Observation
	destination *filewatch.Destination
}

func (o retainedObservation) event() filewatch.Event {
	return filewatch.Event{Capture: o.observation.Capture(), Destination: o.destination}
}

func scanObservation(scan func(...any) error) (retainedObservation, error) {
	var id, generation, raw, scope string
	var destination filewatch.Destination
	var sequence uint64
	if err := scan(&id, &generation, &sequence, &raw, &scope, &destination.SessionID, &destination.RunID); err != nil {
		return retainedObservation{}, err
	}
	var capture filewatch.Capture
	if err := json.Unmarshal([]byte(raw), &capture, json.RejectUnknownMembers(true)); err != nil {
		return retainedObservation{}, errors.Join(errStored, err)
	}
	observation, err := filewatch.NewObservation(capture)
	if err != nil || id != capture.Invocation.ID || generation != capture.Generation || sequence != capture.Sequence {
		return retainedObservation{}, errors.Join(errStored, err)
	}
	retained := retainedObservation{observation: observation, scope: scope}
	if !destination.RunID.IsZero() {
		if !matchesTarget(capture, destination) {
			return retainedObservation{}, errStored
		}
		retained.destination = &destination
	}
	return retained, nil
}

func matchesTarget(capture filewatch.Capture, destination filewatch.Destination) bool {
	target := capture.Trigger.TargetSessionID
	return !destination.SessionID.IsZero() && !destination.RunID.IsZero() && (target == "" || target == destination.SessionID.String())
}

func (s *store) recordAcceptedRun(ctx context.Context, capture filewatch.Capture, destination filewatch.Destination) error {
	if !matchesTarget(capture, destination) {
		return errStored
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := s.db.Executor(ctx).ExecContext(ctx,
			`UPDATE events SET admitted_session_id=?,admitted_run_id=? WHERE id=?`, destination.SessionID, destination.RunID, capture.Invocation.ID)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err == nil && count != 1 {
			return errStored
		}
		return err
	})
}

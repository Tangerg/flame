package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const (
	maxPending = 32
	maxEvents  = 256

	eventID = `event ->> '$.capture.invocation.id'`
	pending = `event -> '$.destination' IS NULL AND event -> '$.refusal' IS NULL`
)

var (
	configurations = pluginstorage.NewState("configuration", filewatch.Initial(), filewatch.Restore)
	storedEvent    = sqljson.New[filewatch.Event]("event")
)

type store struct{ db framesqlite.Database }

func openStore(ctx context.Context, setup backend.Setup, path string) (*store, error) {
	db, err := pluginstorage.Open(ctx, setup, path,
		configurations.Schema(),
		pluginstorage.RuntimeTargetSchema,
		`CREATE TABLE IF NOT EXISTS events (position INTEGER PRIMARY KEY, `+storedEvent.Definition()+`)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS events_id ON events(`+eventID+`)`,
	)
	if err != nil {
		return nil, err
	}
	return &store{db: db}, nil
}

// capture retains an observation of the rule that is still in force.
func (s *store) capture(ctx context.Context, observation filewatch.Observation) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		current, err := configurations.Read(ctx, s.db)
		if err != nil {
			return err
		}
		if current.Revision() != observation.Header().Revision {
			return filewatch.ErrRevision
		}
		connection := s.db.Executor(ctx)
		var waiting int
		if err := connection.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE `+pending).Scan(&waiting); err != nil {
			return err
		}
		if waiting >= maxPending {
			return filewatch.ErrCapacity
		}
		if _, err := connection.ExecContext(ctx, `DELETE FROM events WHERE position IN (
			SELECT position FROM events WHERE NOT (`+pending+`)
			ORDER BY position LIMIT (SELECT max(0, count(*) - ?) FROM events)
		)`, maxEvents-1); err != nil {
			return err
		}
		_, err = connection.ExecContext(ctx, `INSERT INTO events(event) VALUES(?)`, storedEvent.Of(observation.Event()))
		return err
	})
}

func (s *store) pending(ctx context.Context) ([]filewatch.Observation, error) {
	return s.observations(ctx, `WHERE `+pending+` ORDER BY position`)
}

func (s *store) headers(ctx context.Context) ([]filewatch.Header, error) {
	observations, err := s.observations(ctx, `ORDER BY position DESC`)
	headers := make([]filewatch.Header, 0, len(observations))
	for _, observation := range observations {
		headers = append(headers, observation.Header())
	}
	return headers, err
}

func (s *store) event(ctx context.Context, id string) (filewatch.Event, error) {
	found, err := s.observations(ctx, `WHERE `+eventID+` = ?`, id)
	if err != nil {
		return filewatch.Event{}, err
	}
	if len(found) == 0 {
		return filewatch.Event{}, filewatch.ErrNotFound
	}
	return found[0].Event(), nil
}

func (s *store) observations(ctx context.Context, selection string, arguments ...any) ([]filewatch.Observation, error) {
	var observations []filewatch.Observation
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT event FROM events `+selection, arguments...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var event filewatch.Event
			if err := rows.Scan(storedEvent.Into(&event)); err != nil {
				return err
			}
			observation, err := filewatch.NewObservation(event)
			if err != nil {
				return fmt.Errorf("filewatch: restore an observation: %v", err)
			}
			observations = append(observations, observation)
		}
		return rows.Err()
	})
	return observations, err
}

// end records what became of an observation that was still pending.
func (s *store) end(ctx context.Context, observation filewatch.Observation) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE events SET event = ? WHERE `+eventID+` = ? AND `+pending, storedEvent.Of(observation.Event()), observation.ID())
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return errors.Join(err, errors.New("filewatch: the observation has already ended"))
		}
		return nil
	})
}

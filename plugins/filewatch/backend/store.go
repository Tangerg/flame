package main

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"

	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
)

const (
	maxPending = 32
	maxEvents  = 256

	configurationTable = "configuration"

	eventID = `event ->> '$.capture.invocation.id'`
	pending = `event -> '$.destination' IS NULL AND event -> '$.refusal' IS NULL`
)

var errStored = errors.New("filewatch: invalid private data")

type store struct {
	db       sqlite.Database
	settings *pluginstorage.Snapshot[filewatch.Snapshot]
}

func openStore(ctx context.Context, path string) (*store, error) {
	db, err := sqlite.OpenSchema(ctx, path, []string{
		pluginstorage.CommandsSchema,
		pluginstorage.SnapshotSchema(configurationTable),
		pluginstorage.RuntimeTargetSchema,
		`CREATE TABLE IF NOT EXISTS events (position INTEGER PRIMARY KEY, event TEXT NOT NULL CHECK(json_valid(event)))`,
		`CREATE UNIQUE INDEX IF NOT EXISTS events_id ON events(` + eventID + `)`,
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

// capture retains an observation of the rule that is still in force.
func (s *store) capture(ctx context.Context, observation filewatch.Observation) error {
	encoded, err := json.Marshal(observation.Event())
	if err != nil {
		return err
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		current, err := s.configuration(ctx)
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
		_, err = connection.ExecContext(ctx, `INSERT INTO events(event) VALUES(?)`, string(encoded))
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
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT event FROM events `+selection, arguments...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var encoded string
			if err := rows.Scan(&encoded); err != nil {
				return err
			}
			var event filewatch.Event
			if err := json.Unmarshal([]byte(encoded), &event, json.RejectUnknownMembers(true)); err != nil {
				return errors.Join(errStored, err)
			}
			observation, err := filewatch.NewObservation(event)
			if err != nil {
				return errors.Join(errStored, err)
			}
			observations = append(observations, observation)
		}
		return rows.Err()
	})
	return observations, err
}

// end records what became of an observation that was still pending.
func (s *store) end(ctx context.Context, observation filewatch.Observation) error {
	encoded, err := json.Marshal(observation.Event())
	if err != nil {
		return err
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE events SET event = ? WHERE `+eventID+` = ? AND `+pending, string(encoded), observation.ID())
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return errors.Join(errStored, err)
		}
		return nil
	})
}

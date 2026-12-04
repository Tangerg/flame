package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/flame/plugins/analysis/internal/wire"
	"github.com/Tangerg/frame/sdk/go/sqlite"
)

type store struct{ db sqlite.Database }

func openStore(ctx context.Context, path string) (store, error) {
	db, err := sqlite.OpenSchema(ctx, path, []string{
		pluginstorage.CommandsSchema,
		`CREATE TABLE datasets (
			project TEXT NOT NULL,
			dataset TEXT NOT NULL,
			revision INTEGER NOT NULL,
			csv TEXT NOT NULL,
			header TEXT NOT NULL CHECK(json_valid(header)),
			PRIMARY KEY(project, dataset, revision)
		)`,
		`CREATE TABLE results (
			sequence INTEGER PRIMARY KEY,
			project TEXT NOT NULL,
			dataset TEXT NOT NULL,
			revision INTEGER NOT NULL,
			id TEXT NOT NULL UNIQUE,
			body TEXT NOT NULL CHECK(json_valid(body)),
			FOREIGN KEY(project, dataset, revision) REFERENCES datasets(project, dataset, revision)
		)`,
		`CREATE INDEX results_by_dataset ON results(project, dataset, sequence DESC)`,
	})
	return store{db: db}, err
}

func (s store) readProject(ctx context.Context, id string, query func(sqlite.Reader, identity.ProjectID) error) error {
	project, err := identity.ParseProject(id)
	if err != nil {
		return fmt.Errorf("%w: %w", errProject, err)
	}
	return s.db.Read(ctx, func(reader sqlite.Reader) error { return query(reader, project) })
}

func (s store) ingest(ctx context.Context, input wire.ImportInput) (pluginstorage.CommandPlan[wire.Dataset], error) {
	var plan pluginstorage.CommandPlan[wire.Dataset]
	var revision int64
	err := s.readProject(ctx, input.Project, func(reader sqlite.Reader, project identity.ProjectID) error {
		return reader.QueryRowContext(ctx, `SELECT COALESCE(MAX(revision), 0) FROM datasets WHERE project=? AND dataset=?`,
			project, input.DatasetID).Scan(&revision)
	})
	if err != nil {
		return plan, err
	}
	if revision != input.ExpectedRevision {
		return plan, errRevision
	}
	sales, issues, err := parseSales(input.CSV)
	if err != nil {
		return plan, err
	}
	header := wire.Dataset{
		DatasetID: input.DatasetID, Revision: revision + 1, Filename: input.Filename,
		SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(input.CSV))), Rows: len(sales), Issues: issues,
	}
	body, err := json.Marshal(header)
	if err != nil {
		return plan, err
	}
	return pluginstorage.NewCommandPlan(header, func(ctx context.Context) error {
		_, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO datasets VALUES (?,?,?,?,?)`,
			input.Project, header.DatasetID, header.Revision, input.CSV, string(body))
		return err
	})
}

func (s store) source(ctx context.Context, input wire.ExactDataset) (wire.Source, error) {
	var output wire.Source
	var header string
	err := s.readProject(ctx, input.Project, func(reader sqlite.Reader, project identity.ProjectID) error {
		return reader.QueryRowContext(ctx, `SELECT csv, header FROM datasets WHERE project=? AND dataset=? AND revision=?`,
			project, input.DatasetID, input.Revision).Scan(&output.CSV, &header)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return wire.Source{}, errNotFound
	}
	if err != nil {
		return wire.Source{}, err
	}
	err = json.Unmarshal([]byte(header), &output.Dataset)
	return output, err
}

func (s store) datasets(ctx context.Context, projectID string) ([]wire.Dataset, error) {
	headers := []wire.Dataset{}
	err := s.readProject(ctx, projectID, func(reader sqlite.Reader, project identity.ProjectID) error {
		rows, err := reader.QueryContext(ctx, `SELECT current.header FROM datasets AS current
			WHERE current.project=? AND current.revision=(
				SELECT MAX(revision) FROM datasets WHERE project=current.project AND dataset=current.dataset)
			ORDER BY current.dataset`, project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var header string
			var dataset wire.Dataset
			if err := rows.Scan(&header); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(header), &dataset); err != nil {
				return err
			}
			headers = append(headers, dataset)
		}
		return rows.Err()
	})
	return headers, err
}

func (s store) calculate(ctx context.Context, input wire.RunInput) (pluginstorage.CommandPlan[wire.Result], error) {
	var plan pluginstorage.CommandPlan[wire.Result]
	source, err := s.source(ctx, input.ExactDataset)
	if err != nil {
		return plan, err
	}
	sales, _, err := parseSales(source.CSV)
	if err != nil {
		return plan, err
	}
	if len(sales) == 0 {
		return plan, errNoSales
	}
	months, totals, definition, err := computeSales(ctx, sales, input.Parameters)
	if err != nil {
		return plan, err
	}
	result := wire.Result{
		ID: strings.ToLower(rand.Text()), FinishedAt: time.Now().UTC().Format(time.RFC3339Nano), Parameters: input.Parameters,
		Dataset: source.Dataset, Definition: definition, Months: months, Totals: totals,
	}
	body, err := json.Marshal(result)
	if err != nil {
		return plan, err
	}
	return pluginstorage.NewCommandPlan(result, func(ctx context.Context) error {
		_, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO results(project, dataset, revision, id, body) VALUES (?,?,?,?,?)`,
			input.Project, input.DatasetID, input.Revision, result.ID, string(body))
		return err
	})
}

func (s store) results(ctx context.Context, input wire.DatasetRef) ([]wire.ResultRef, error) {
	results := []wire.ResultRef{}
	err := s.readProject(ctx, input.Project, func(reader sqlite.Reader, project identity.ProjectID) error {
		rows, err := reader.QueryContext(ctx, `SELECT id, revision, json_extract(body, '$.parameters.costBasisPoints'),
			json_extract(body, '$.finishedAt') FROM results WHERE project=? AND dataset=? ORDER BY sequence DESC LIMIT 24`,
			project, input.DatasetID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var result wire.ResultRef
			if err := rows.Scan(&result.ID, &result.DatasetRevision, &result.Parameters.CostBasisPoints, &result.FinishedAt); err != nil {
				return err
			}
			results = append(results, result)
		}
		return rows.Err()
	})
	return results, err
}

func (s store) result(ctx context.Context, input wire.ResultInput) (wire.ResultView, error) {
	var output wire.ResultView
	var body string
	err := s.readProject(ctx, input.Project, func(reader sqlite.Reader, project identity.ProjectID) error {
		return reader.QueryRowContext(ctx, `SELECT result.body,
			NOT EXISTS(SELECT 1 FROM datasets WHERE project=result.project AND dataset=result.dataset AND revision>result.revision)
			AND NOT EXISTS(SELECT 1 FROM results WHERE project=result.project AND dataset=result.dataset
				AND revision=result.revision AND sequence>result.sequence)
			FROM results AS result WHERE result.project=? AND result.id=?`, project, input.ResultID).
			Scan(&body, &output.Current)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return wire.ResultView{}, errNotFound
	}
	if err != nil {
		return wire.ResultView{}, err
	}
	err = json.Unmarshal([]byte(body), &output.Result)
	return output, err
}

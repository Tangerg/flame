package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

type store struct {
	db framesqlite.Database
}

func openStore(ctx context.Context, setup backend.Setup, data string) (*store, error) {
	statements := []string{fmt.Sprintf(`CREATE TABLE IF NOT EXISTS reviews (
 id TEXT PRIMARY KEY CHECK (id = '%s'),
 title TEXT NOT NULL CHECK (length(title) > 0),
 status TEXT NOT NULL CHECK (status IN ('%s', '%s')),
 revision INTEGER NOT NULL CHECK (revision BETWEEN 1 AND %d)
)`, reviews.ExampleReviewID, reviews.Open, reviews.Resolved, int64(exactint.Maximum)), fmt.Sprintf(`INSERT INTO reviews VALUES ('%s', 'Inspect the plugin ownership boundary', '%s', 1)`, reviews.ExampleReviewID, reviews.Open)}
	db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, "reviews.db"), statements...)
	if err != nil {
		return nil, fmt.Errorf("reviews: open private database: %w", err)
	}
	return &store{db: db}, nil
}

func (s *store) list(ctx context.Context) ([]reviews.Snapshot, error) {
	var snapshot reviews.Snapshot
	if err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT id, title, status, revision FROM reviews`).Scan(&snapshot.ID, &snapshot.Title, &snapshot.Status, &snapshot.Revision)
	}); err != nil {
		return nil, err
	}
	review, err := restoreReview(snapshot)
	if err != nil {
		return nil, err
	}
	return []reviews.Snapshot{review.snapshot()}, nil
}

func (s *store) update(ctx context.Context, command frame.Invocation, input reviews.Update) (reviews.UpdateResult, error) {
	result, err := pluginstorage.Invoke(ctx, s.db, command, nil, func(ctx context.Context) (pluginstorage.CommandPlan[reviews.UpdateResult], error) {
		var decision reviews.UpdateResult
		if err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
			var err error
			decision, err = decideUpdate(ctx, reader, input)
			return err
		}); err != nil {
			return pluginstorage.CommandPlan[reviews.UpdateResult]{}, err
		}
		if decision.Type != reviews.Updated {
			return pluginstorage.NewCommandPlan(decision, nil)
		}
		return pluginstorage.NewCommandPlan(decision, func(ctx context.Context) error {
			snapshot := decision.Review
			_, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE reviews SET status = ?, revision = ? WHERE id = ?`, snapshot.Status, snapshot.Revision, snapshot.ID)
			return err
		})
	})
	if refusal, ok := frame.RefusalOf(err); ok && errors.Is(refusal, frame.ErrConflict) {
		return reviews.UpdateResult{Type: reviews.IdentityConflict}, nil
	}
	return result, err
}

func decideUpdate(ctx context.Context, reader framesqlite.Reader, input reviews.Update) (reviews.UpdateResult, error) {
	if !input.ValidChange() {
		return reviews.UpdateResult{Type: reviews.Invalid}, nil
	}
	var snapshot reviews.Snapshot
	err := reader.QueryRowContext(ctx, `SELECT id, title, status, revision FROM reviews WHERE id = ?`, input.ID).Scan(&snapshot.ID, &snapshot.Title, &snapshot.Status, &snapshot.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return reviews.UpdateResult{Type: reviews.NotFound}, nil
	}
	if err != nil {
		return reviews.UpdateResult{}, err
	}
	review, err := restoreReview(snapshot)
	if err != nil {
		return reviews.UpdateResult{}, err
	}
	next, err := review.change(input.ExpectedRevision, input.Status)
	if errors.Is(err, errConflict) {
		return reviews.UpdateResult{Type: reviews.Conflict, Review: &snapshot}, nil
	}
	if errors.Is(err, errRevisionExhausted) {
		return reviews.UpdateResult{Type: reviews.RevisionExhausted}, nil
	}
	if err != nil {
		return reviews.UpdateResult{}, err
	}
	snapshot = next.snapshot()
	return reviews.UpdateResult{Type: reviews.Updated, Review: &snapshot}, nil
}

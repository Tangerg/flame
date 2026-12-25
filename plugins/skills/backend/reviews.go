package main

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/skill"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const (
	reviewsSchema = `CREATE TABLE IF NOT EXISTS reviews (
		proposal TEXT PRIMARY KEY,
		draft TEXT NOT NULL CHECK(json_valid(draft)),
		repository TEXT NOT NULL GENERATED ALWAYS AS (coalesce(draft ->> '$.repository', '')) VIRTUAL,
		name TEXT NOT NULL GENERATED ALWAYS AS (draft ->> '$.skill.name') VIRTUAL,
		status TEXT NOT NULL CHECK(status IN ('open','approved','rejected'))
	)`
	openReviewsSchema = `CREATE UNIQUE INDEX IF NOT EXISTS open_reviews ON reviews(repository, name) WHERE status = 'open'`
)

const refusalHumanRequired = "human_required"

func staleReview() error {
	return &frame.Refusal{Code: skillprovider.StaleReview, Message: "the proposal is no longer available for this decision"}
}

func reviewMethods(db framesqlite.Database) ([]frame.Implementation, error) {
	propose, e1 := skillprovider.ProposeMethod()
	list, e2 := skillprovider.ReviewsMethod()
	read, e3 := skillprovider.ReviewMethod()
	approve, e4 := skillprovider.ApproveMethod()
	reject, e5 := skillprovider.RejectMethod()
	if err := errors.Join(e1, e2, e3, e4, e5); err != nil {
		return nil, err
	}
	reviews := reviewStore{db: db}
	proposing, e1 := propose.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, draft skillprovider.Draft) (skillprovider.ReviewRef, error) {
		return pluginstorage.Invoke(ctx, db, invocation, nil, func(ctx context.Context) (pluginstorage.CommandPlan[skillprovider.ReviewRef], error) {
			ref := skillprovider.ReviewRef{Command: invocation.CommandID()}
			open, err := reviews.prepareOpen(ctx, ref, draft)
			if err != nil {
				return pluginstorage.CommandPlan[skillprovider.ReviewRef]{}, err
			}
			return pluginstorage.NewCommandPlan(ref, open)
		})
	})
	listing, e2 := list.ImplementQuery(reviews.list)
	reading, e3 := read.ImplementQuery(reviews.read)
	approving, e4 := pluginstorage.CommandImplementation(db, approve, nil, reviews.decide(skill.Approved))
	rejecting, e5 := pluginstorage.CommandImplementation(db, reject, nil, reviews.decide(skill.Rejected))
	return []frame.Implementation{proposing, listing, reading, approving, rejecting}, errors.Join(e1, e2, e3, e4, e5)
}

type reviewStore struct{ db framesqlite.Database }

// prepareOpen replaces the open review of the same skill, because only the
// latest draft can still be approved.
func (s reviewStore) prepareOpen(ctx context.Context, ref skillprovider.ReviewRef, draft skillprovider.Draft) (func(context.Context) error, error) {
	var others int
	if err := s.db.Executor(ctx).QueryRowContext(ctx, `SELECT count(*) FROM reviews WHERE status='open' AND repository=? AND name<>?`, draft.Repository, draft.Skill.Name).Scan(&others); err != nil {
		return nil, err
	}
	if others >= skill.MaxPendingProposalsPerScope {
		return nil, &frame.Refusal{Code: skillprovider.ReviewQueueFull, Message: fmt.Sprintf("%d other proposals for this library still wait for a decision", others)}
	}
	document, err := json.Marshal(draft)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		connection := s.db.Executor(ctx)
		if _, err := connection.ExecContext(ctx, `DELETE FROM reviews WHERE status='open' AND repository=? AND name=?`, draft.Repository, draft.Skill.Name); err != nil {
			return err
		}
		_, err := connection.ExecContext(ctx, `INSERT INTO reviews(proposal,draft,status) VALUES(?,?,?)`, ref.Command, string(document), skill.Open)
		return err
	}, nil
}

func (s reviewStore) list(ctx context.Context, filter skillprovider.ReviewFilter) (skillprovider.ReviewList, error) {
	list := skillprovider.ReviewList{Reviews: []skillprovider.ReviewRef{}}
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT proposal FROM reviews WHERE repository IN ('',?) AND ? IN ('',status) ORDER BY repository,name,proposal`, filter.Repository, filter.Status)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ref skillprovider.ReviewRef
			if err := rows.Scan(&ref.Command); err != nil {
				return err
			}
			list.Reviews = append(list.Reviews, ref)
		}
		return rows.Err()
	})
	return list, err
}

func (s reviewStore) read(ctx context.Context, ref skillprovider.ReviewRef) (skillprovider.Review, error) {
	var review skillprovider.Review
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		var draft []byte
		err := reader.QueryRowContext(ctx, `SELECT draft,status FROM reviews WHERE proposal=?`, ref.Command).Scan(&draft, &review.Status)
		if errors.Is(err, sql.ErrNoRows) {
			return staleReview()
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(draft, &review.Draft)
	})
	return review, err
}

func (s reviewStore) decide(decision skill.ReviewStatus) func(context.Context, skillprovider.ReviewRef) (pluginstorage.CommandPlan[struct{}], error) {
	return func(ctx context.Context, ref skillprovider.ReviewRef) (pluginstorage.CommandPlan[struct{}], error) {
		if err := requireHuman(ctx); err != nil {
			return pluginstorage.CommandPlan[struct{}]{}, err
		}
		var open bool
		if err := s.db.Executor(ctx).QueryRowContext(ctx, `SELECT count(*) FROM reviews WHERE proposal=? AND status='open'`, ref.Command).Scan(&open); err != nil {
			return pluginstorage.CommandPlan[struct{}]{}, err
		}
		if !open {
			return pluginstorage.CommandPlan[struct{}]{}, staleReview()
		}
		return pluginstorage.NewCommandPlan(struct{}{}, func(ctx context.Context) error {
			_, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE reviews SET status=? WHERE proposal=?`, decision, ref.Command)
			return err
		})
	}
}

func requireHuman(ctx context.Context) error {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || invocation.Origin != extension.Human {
		return &frame.Refusal{Code: refusalHumanRequired, Message: "an explicit human review is required"}
	}
	return nil
}

package main

import (
	"context"
	"database/sql"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/skill"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const reviewsSchema = `CREATE TABLE IF NOT EXISTS reviews (
	library TEXT NOT NULL, name TEXT NOT NULL, proposal TEXT NOT NULL UNIQUE,
	decision TEXT, PRIMARY KEY(library,name)
)`

const (
	refusalHumanRequired     = "human_required"
	refusalInvalidSkillDraft = "invalid_skill_draft"
)

func staleReview() error {
	return &frame.Refusal{Code: skilllearning.StaleReview, Message: "the proposal is no longer available for this decision"}
}

func reviewMethods(db framesqlite.Database) ([]frame.Implementation, error) {
	propose, e1 := skilllearning.ProposeMethod()
	queue, e2 := skilllearning.QueueMethod()
	approve, e3 := skilllearning.ApproveMethod()
	confirm, e4 := skilllearning.ConfirmMethod()
	reject, e5 := skilllearning.RejectMethod()
	if err := errors.Join(e1, e2, e3, e4, e5); err != nil {
		return nil, err
	}
	reviews := reviewQueue{db: db}
	staging, e1 := reviewCommand(db, propose, reviews.stage)
	pending, e2 := queue.ImplementQuery(reviews.pending)
	approving, e3 := reviewCommand(db, approve, reviews.authorize)
	confirming, e4 := reviewCommand(db, confirm, reviews.confirm)
	rejecting, e5 := reviewCommand(db, reject, reviews.reject)
	return []frame.Implementation{staging, pending, approving, confirming, rejecting}, errors.Join(e1, e2, e3, e4, e5)
}

// A review command is its own calling owner, so its receipt and its invocation
// share one identity.
func reviewCommand[P, R any](db framesqlite.Database, method frame.TypedMethod[P, R], prepare func(context.Context, P) (pluginstorage.CommandPlan[R], error)) (frame.Implementation, error) {
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ P) (R, error) {
		var zero R
		caller, found := framecall.InvocationFrom(ctx)
		if !found || caller.ID != invocation.CommandID() {
			return zero, frame.ErrConflict
		}
		return pluginstorage.Command(ctx, db, invocation.Member(), caller.ID, invocation.Input(), nil, prepare)
	})
}

type reviewQueue struct{ db framesqlite.Database }

func (r reviewQueue) stage(ctx context.Context, draft skilllearning.Draft) (pluginstorage.CommandPlan[skilllearning.ReviewRef], error) {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return pluginstorage.CommandPlan[skilllearning.ReviewRef]{}, frame.ErrConflict
	}
	persist, err := r.prepareStage(ctx, invocation.ID, draft)
	if err != nil {
		return pluginstorage.CommandPlan[skilllearning.ReviewRef]{}, err
	}
	return pluginstorage.NewCommandPlan(skilllearning.ReviewRef{Command: invocation.ID}, persist)
}

func (r reviewQueue) prepareStage(ctx context.Context, command string, draft skilllearning.Draft) (func(context.Context) error, error) {
	connection := r.db.Executor(ctx)
	var decision sql.NullString
	err := connection.QueryRowContext(ctx, `SELECT decision FROM reviews WHERE library=? AND name=?`, draft.Library, draft.Skill.Name).Scan(&decision)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		var count int
		if err := connection.QueryRowContext(ctx, `SELECT count(*) FROM reviews WHERE library=?`, draft.Library).Scan(&count); err != nil {
			return nil, err
		}
		if count >= skill.MaxPendingProposalsPerScope {
			return nil, staleReview()
		}
	case err != nil:
		return nil, err
	case decision.Valid:
		return nil, staleReview()
	}
	library, name := draft.Library, draft.Skill.Name
	return func(ctx context.Context) error {
		_, err := r.db.Executor(ctx).ExecContext(ctx, `INSERT INTO reviews(library,name,proposal) VALUES(?,?,?) ON CONFLICT(library,name) DO UPDATE SET proposal=excluded.proposal`, library, name, command)
		return err
	}, nil
}

func (r reviewQueue) pending(ctx context.Context, libraries skilllearning.Libraries) (skilllearning.Queue, error) {
	queue := skilllearning.Queue{Proposals: []skilllearning.ReviewRef{}}
	err := r.db.Read(ctx, func(reader framesqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT proposal FROM reviews WHERE library IN (?,?) ORDER BY library,name`, libraries.Repository, libraries.User)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ref skilllearning.ReviewRef
			if err := rows.Scan(&ref.Command); err != nil {
				return err
			}
			queue.Proposals = append(queue.Proposals, ref)
		}
		return rows.Err()
	})
	return queue, err
}

func humanDecision(ctx context.Context) (framecall.Invocation, error) {
	inv, found := framecall.InvocationFrom(ctx)
	if !found || inv.Origin != extension.Human {
		return inv, &frame.Refusal{Code: refusalHumanRequired, Message: "an explicit human review is required"}
	}
	return inv, nil
}

func (r reviewQueue) decision(ctx context.Context, proposal string) (sql.NullString, error) {
	var decision sql.NullString
	err := r.db.Executor(ctx).QueryRowContext(ctx, `SELECT decision FROM reviews WHERE proposal=?`, proposal).Scan(&decision)
	if errors.Is(err, sql.ErrNoRows) {
		return decision, staleReview()
	}
	return decision, err
}

func (r reviewQueue) authorize(ctx context.Context, ref skilllearning.ReviewRef) (pluginstorage.CommandPlan[skilllearning.Permit], error) {
	invocation, err := humanDecision(ctx)
	if err != nil {
		return pluginstorage.CommandPlan[skilllearning.Permit]{}, err
	}
	decision, err := r.decision(ctx, ref.Command)
	if err != nil {
		return pluginstorage.CommandPlan[skilllearning.Permit]{}, err
	}
	if decision.Valid {
		return pluginstorage.NewCommandPlan(skilllearning.Permit{Decision: decision.String}, nil)
	}
	return pluginstorage.NewCommandPlan(skilllearning.Permit{Decision: invocation.ID}, func(ctx context.Context) error {
		_, err := r.db.Executor(ctx).ExecContext(ctx, `UPDATE reviews SET decision=? WHERE proposal=?`, invocation.ID, ref.Command)
		return err
	})
}

func (r reviewQueue) confirm(ctx context.Context, publication skilllearning.Publication) (pluginstorage.CommandPlan[struct{}], error) {
	if _, err := humanDecision(ctx); err != nil {
		return pluginstorage.CommandPlan[struct{}]{}, err
	}
	decision, err := r.decision(ctx, publication.Proposal.Command)
	if err != nil {
		return pluginstorage.CommandPlan[struct{}]{}, err
	}
	if !decision.Valid || decision.String != publication.Permit.Decision {
		return pluginstorage.CommandPlan[struct{}]{}, staleReview()
	}
	return pluginstorage.NewCommandPlan(struct{}{}, func(ctx context.Context) error {
		_, err := r.db.Executor(ctx).ExecContext(ctx, `DELETE FROM reviews WHERE proposal=?`, publication.Proposal.Command)
		return err
	})
}

func (r reviewQueue) reject(ctx context.Context, ref skilllearning.ReviewRef) (pluginstorage.CommandPlan[struct{}], error) {
	if _, err := humanDecision(ctx); err != nil {
		return pluginstorage.CommandPlan[struct{}]{}, err
	}
	decision, err := r.decision(ctx, ref.Command)
	if err != nil {
		return pluginstorage.CommandPlan[struct{}]{}, err
	}
	if decision.Valid {
		return pluginstorage.CommandPlan[struct{}]{}, staleReview()
	}
	return pluginstorage.NewCommandPlan(struct{}{}, func(ctx context.Context) error {
		_, err := r.db.Executor(ctx).ExecContext(ctx, `DELETE FROM reviews WHERE proposal=?`, ref.Command)
		return err
	})
}

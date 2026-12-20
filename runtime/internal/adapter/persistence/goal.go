package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type GoalStore struct{ db *database }

func newGoalStore(db *database) *GoalStore {
	return &GoalStore{db: db}
}

func (g *GoalStore) Get(ctx context.Context, sessionID identity.SessionID) (goal.Current, error) {
	unwritten, err := goal.Unwritten(sessionID)
	if err != nil {
		return goal.Current{}, err
	}
	current := unwritten
	err = g.db.read(ctx, func(ctx context.Context) error {
		row := g.db.connection(ctx).QueryRowContext(ctx, `SELECT session_id, objective, status, reason_code, reason_detail, provider, model, reasoning_effort, capabilities, author, max_model_calls, incarnation_id, revision, created_at, updated_at
			 FROM goals WHERE session_id = ?`, sessionID)
		snapshot, err := scanGoal(row)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		loaded, err := g.restore(ctx, snapshot)
		if err != nil {
			return err
		}
		current, err = goal.CurrentOf(loaded)
		if err != nil {
			return fmt.Errorf("sqlite: own Goal: %w", err)
		}
		return nil
	})
	if err != nil {
		return goal.Current{}, err
	}
	return current, nil
}

// INSERT-if-absent, not INSERT OR REPLACE: a stale writer whose row was cleared
// must not resurrect it.
func (g *GoalStore) Save(ctx context.Context, replacement goal.Replacement) (bool, error) {
	return scopedValue(ctx, g.db.write, func(ctx context.Context) (bool, error) {
		record := replacement.State()
		expected := replacement.ExpectedVersion()
		snapshot := record.Snapshot()
		author, err := encodeStoredJSON(snapshot.Author)
		if err != nil {
			return false, err
		}
		capabilities, err := encodeRunCapabilities(snapshot.Capabilities)
		if err != nil {
			return false, fmt.Errorf("sqlite: encode goal capabilities: %w", err)
		}
		if expected.IsUnwritten() {
			res, execContextErr := g.db.connection(ctx).ExecContext(ctx, `INSERT INTO goals(session_id, objective, status, reason_code, reason_detail, provider, model, reasoning_effort, capabilities, author, max_model_calls, incarnation_id, revision, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(session_id) DO NOTHING`, snapshot.SessionID, snapshot.Objective, string(snapshot.Status), string(snapshot.ReasonCode), storedGoalReasonDetail(snapshot), snapshot.ModelSelection.Provider(), snapshot.ModelSelection.Model(), snapshot.ModelSelection.ReasoningEffort(), capabilities, string(author), snapshot.MaxModelCalls, snapshot.IncarnationID.String(), snapshot.Revision, snapshot.CreatedAt.UnixNano(), snapshot.UpdatedAt.UnixNano())
			if execContextErr != nil {
				return false, fmt.Errorf("sqlite: insert goal: %w", execContextErr)
			}
			applied, execContextErr := rowsAffected(res)
			if execContextErr != nil || !applied {
				return applied, execContextErr
			}
			return true, nil
		}
		expectedIncarnation, committed := expected.IncarnationID()
		expectedRevision, revisionCommitted := expected.Revision()
		if !committed || !revisionCommitted {
			return false, errors.New("sqlite: committed Goal version lost identity")
		}
		if snapshot.IncarnationID != expectedIncarnation {
			applied, err := g.recordEnd(ctx, expected, goal.Revised, snapshot.CreatedAt)
			if err != nil || !applied {
				return false, err
			}
		}
		res, err := g.db.connection(ctx).ExecContext(ctx, `UPDATE goals SET objective = ?, status = ?, reason_code = ?, reason_detail = ?, provider = ?, model = ?, reasoning_effort = ?, capabilities = ?, author = ?, max_model_calls=?, incarnation_id = ?, revision = ?, created_at = ?, updated_at = ?
		 WHERE session_id = ? AND incarnation_id = ? AND revision = ?`, snapshot.Objective, string(snapshot.Status), string(snapshot.ReasonCode), storedGoalReasonDetail(snapshot), snapshot.ModelSelection.Provider(), snapshot.ModelSelection.Model(), snapshot.ModelSelection.ReasoningEffort(), capabilities, string(author), snapshot.MaxModelCalls, snapshot.IncarnationID.String(), snapshot.Revision, snapshot.CreatedAt.UnixNano(), snapshot.UpdatedAt.UnixNano(), snapshot.SessionID, expectedIncarnation.String(), expectedRevision)
		if err != nil {
			return false, fmt.Errorf("sqlite: save goal: %w", err)
		}
		applied, err := rowsAffected(res)
		if err != nil || !applied {
			return applied, err
		}
		return true, nil
	})
}

func rowsAffected(res sql.Result) (bool, error) {
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: goal rows affected: %w", err)
	}
	return n == 1, nil
}

func (g *GoalStore) Clear(ctx context.Context, sessionID identity.SessionID) error {
	return g.db.write(ctx, func(ctx context.Context) error {
		if err := validateResource("clear Goal", sessionID); err != nil {
			return err
		}
		if _, err := g.db.connection(ctx).ExecContext(ctx, `DELETE FROM goals WHERE session_id = ?`, sessionID); err != nil {
			return fmt.Errorf("sqlite: clear goal: %w", err)
		}
		_, err := g.db.connection(ctx).ExecContext(ctx, `DELETE FROM goal_endings WHERE session_id=?`, sessionID)
		return err
	})
}

func (g *GoalStore) ClearIf(ctx context.Context, sessionID identity.SessionID, expected goal.Version, cause goal.EndCause, at time.Time) (bool, error) {
	return scopedValue(ctx, g.db.write, func(ctx context.Context) (bool, error) {
		if err := validateResource("clear Goal with version", sessionID); err != nil {
			return false, err
		}
		incarnationID, committed := expected.IncarnationID()
		revision, revisionCommitted := expected.Revision()
		if err := expected.Validate(); err != nil || !committed || !revisionCommitted || expected.SessionID() != sessionID {
			return false, fmt.Errorf("sqlite: clear Goal with invalid version: %w", errors.Join(err, goal.ErrInvalid))
		}
		applied, err := g.recordEnd(ctx, expected, cause, at)
		if err != nil || !applied {
			return false, err
		}
		res, err := g.db.connection(ctx).ExecContext(ctx, `DELETE FROM goals WHERE session_id = ? AND incarnation_id = ? AND revision = ?`, sessionID, incarnationID.String(), revision)
		if err != nil {
			return false, fmt.Errorf("sqlite: clear goal (cas): %w", err)
		}
		return rowsAffected(res)
	})
}

func (g *GoalStore) List(ctx context.Context) ([]goal.Goal, error) {
	var out []goal.Goal
	err := g.db.read(ctx, func(ctx context.Context) error {
		rows, err := g.db.connection(ctx).QueryContext(ctx, `SELECT session_id, objective, status, reason_code, reason_detail, provider, model, reasoning_effort, capabilities, author, max_model_calls, incarnation_id, revision, created_at, updated_at FROM goals`)
		if err != nil {
			return fmt.Errorf("sqlite: list goals: %w", err)
		}
		defer rows.Close()
		var snapshots []goal.Snapshot
		for rows.Next() {
			snapshot, err := scanGoal(rows)
			if err != nil {
				return err
			}
			snapshots = append(snapshots, snapshot)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("sqlite: list goals: %w", err)
		}
		out = make([]goal.Goal, 0, len(snapshots))
		for _, snapshot := range snapshots {
			loaded, err := g.restore(ctx, snapshot)
			if err != nil {
				return err
			}
			out = append(out, loaded)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func scanGoal(row scanRow) (goal.Snapshot, error) {
	var (
		sessionID                        identity.SessionID
		objective, incarnationID         string
		revision                         uint64
		status                           string
		reasonCode                       string
		reasonDetail                     string
		provider, model, reasoningEffort string
		capabilitiesJSON                 string
		createdAt, updatedAt             int64
	)
	var authorJSON string
	var maxModelCalls int64
	if err := row.Scan(&sessionID, &objective, &status, &reasonCode, &reasonDetail, &provider, &model, &reasoningEffort, &capabilitiesJSON, &authorJSON, &maxModelCalls, &incarnationID, &revision, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return goal.Snapshot{}, err
		}
		return goal.Snapshot{}, fmt.Errorf("sqlite: scan goal: %w", err)
	}
	selection, err := flamemodel.NewWithReasoningEffort(provider, model, reasoningEffort)
	if err != nil {
		return goal.Snapshot{}, fmt.Errorf("sqlite: decode goal model selection: %w", err)
	}
	capabilities, err := decodeRunCapabilities(capabilitiesJSON)
	if err != nil {
		return goal.Snapshot{}, fmt.Errorf("sqlite: decode goal capabilities: %w", err)
	}
	incarnation, err := goalref.ParseIncarnation(incarnationID)
	if err != nil {
		return goal.Snapshot{}, fmt.Errorf("sqlite: decode goal incarnation: %w", err)
	}
	snapshot := goal.Snapshot{MaxModelCalls: maxModelCalls, SessionID: sessionID, Objective: objective, Status: goal.Status(status), ReasonCode: goalworkflow.GoalReasonCode(reasonCode), ModelSelection: selection, Capabilities: capabilities, IncarnationID: incarnation, Revision: revision, CreatedAt: time.Unix(0, createdAt).UTC(), UpdatedAt: time.Unix(0, updatedAt).UTC()}
	if err := decodeStoredJSON([]byte(authorJSON), &snapshot.Author); err != nil {
		return goal.Snapshot{}, err
	}
	switch snapshot.ReasonCode {
	case goalworkflow.GoalReasonRunNotCompleted:
		snapshot.ReasonRunOutcome = runoutcome.Kind(reasonDetail)
	case goalworkflow.GoalReasonBlockedByModel:
		snapshot.ReasonExplanation = reasonDetail
	default:
		if reasonDetail != "" {
			return goal.Snapshot{}, fmt.Errorf("sqlite: goal reason %q carries detail", reasonCode)
		}
	}
	return snapshot, nil
}

func storedGoalReasonDetail(snapshot goal.Snapshot) string {
	if snapshot.ReasonExplanation != "" {
		return snapshot.ReasonExplanation
	}
	return string(snapshot.ReasonRunOutcome)
}

func (g *GoalStore) restore(ctx context.Context, snapshot goal.Snapshot) (goal.Goal, error) {
	var err error
	snapshot.Used, err = g.usage(ctx, snapshot.SessionID, snapshot.IncarnationID)
	if err != nil {
		return goal.Goal{}, err
	}
	err = g.db.connection(ctx).QueryRowContext(ctx, `SELECT run_id FROM runs WHERE session_id=? AND goal_incarnation_id=? AND `+activeRootRunPredicate, snapshot.SessionID, snapshot.IncarnationID.String()).Scan(&snapshot.CurrentRunID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return goal.Goal{}, err
	}
	return goal.Restore(snapshot)
}

func (g *GoalStore) usage(ctx context.Context, sessionID identity.SessionID, incarnationID goalref.IncarnationID) (goal.Usage, error) {
	rows, err := g.db.connection(ctx).QueryContext(ctx, `SELECT `+runColumns+` FROM runs AS r `+runReadJoins+`
		   JOIN runs AS root ON root.run_id = CASE
		        WHEN r.root_run_id = '' THEN r.run_id ELSE r.root_run_id END
		  WHERE root.session_id = ? AND root.goal_incarnation_id = ? AND root.state = ?`, sessionID, incarnationID.String(), string(run.Finished))
	if err != nil {
		return goal.Usage{}, fmt.Errorf("sqlite: read goal Runs: %w", err)
	}
	defer rows.Close()
	var charged []run.Run
	for rows.Next() {
		value, err := scanRun(rows)
		if err != nil {
			return goal.Usage{}, fmt.Errorf("sqlite: scan goal Run: %w", err)
		}
		charged = append(charged, value)
	}
	if err := rows.Err(); err != nil {
		return goal.Usage{}, fmt.Errorf("sqlite: read goal Runs: %w", err)
	}

	usage, err := goal.UsageOf(sessionID, incarnationID, charged)
	if err != nil {
		return goal.Usage{}, err
	}
	err = g.db.connection(ctx).QueryRowContext(ctx, `SELECT COALESCE(SUM(`+admittedModelCalls+`),0) FROM runs r WHERE r.session_id=? AND r.goal_incarnation_id=? AND r.state=?`, sessionID, incarnationID.String(), run.Finished).Scan(&usage.Calls)
	return usage, err
}

func (g *GoalStore) recordEnd(ctx context.Context, expected goal.Version, cause goal.EndCause, at time.Time) (bool, error) {
	incarnation, _ := expected.IncarnationID()
	revision, _ := expected.Revision()
	result, err := g.db.connection(ctx).ExecContext(ctx, `INSERT INTO goal_endings(session_id,incarnation_id,author,ended_at,cause)
 SELECT session_id,incarnation_id,author,?,? FROM goals WHERE session_id=? AND incarnation_id=? AND revision=?`, at.UnixNano(), cause, expected.SessionID(), incarnation.String(), revision)
	if err != nil {
		return false, err
	}
	return rowsAffected(result)
}

func (g *GoalStore) Slot(ctx context.Context, id identity.SessionID) (goal.Slot, error) {
	return scopedValue(ctx, g.db.read, func(tx context.Context) (goal.Slot, error) {
		var slot goal.Slot
		history, err := g.db.sessionHistoryID(tx, id)
		if err != nil {
			return slot, err
		}
		slot.HistoryID = history
		slot.Current, err = g.Get(tx, id)
		if err != nil {
			return slot, err
		}
		var last goal.End
		var incarnation, author string
		var endedAt int64
		err = g.db.connection(tx).QueryRowContext(tx, `SELECT incarnation_id,author,ended_at,cause FROM goal_endings WHERE session_id=? ORDER BY seq DESC LIMIT 1`, id).Scan(&incarnation, &author, &endedAt, &last.Cause)
		if errors.Is(err, sql.ErrNoRows) {
			return slot, nil
		}
		if err != nil {
			return slot, err
		}
		if err := decodeStoredJSON([]byte(author), &last.Author); err != nil {
			return slot, err
		}
		last.IncarnationID, err = goalref.ParseIncarnation(incarnation)
		if err != nil {
			return slot, err
		}
		last.EndedAt = time.Unix(0, endedAt).UTC()
		last.Used, err = g.usage(tx, id, last.IncarnationID)
		if err != nil {
			return slot, err
		}
		slot.Last = &last
		return slot, nil
	})
}

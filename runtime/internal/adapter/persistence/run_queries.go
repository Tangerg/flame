package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

const runColumns = `r.run_id, r.session_id, r.spawned_by_item_id, r.parent_run_id, r.root_run_id,
	r.active_segment_id, r.outcome,
	r.provider, r.model, r.reasoning_effort, r.goal_incarnation_id, r.ending,
	r.steps, r.active_duration_ns, r.usage, r.context_tokens, r.unresolved_effects,
	r.capabilities, r.max_model_calls,
	r.message_mark, r.created_at, r.finished_at, r.updated_at, i.payload`
const runReadJoins = `LEFT JOIN interrupts AS i
		   ON i.root_run_id = CASE
		        WHEN r.root_run_id = '' THEN r.run_id
		        ELSE r.root_run_id
		      END`
const rootRunPredicate = `root_run_id = ''`
const nonTerminalRunPredicate = `state != '` + string(rundomain.Finished) + `'`
const activeRootRunPredicate = nonTerminalRunPredicate + ` AND ` + rootRunPredicate

func (r *RunStore) HasRootRun(ctx context.Context, sessionID identity.SessionID) (bool, error) {
	if err := validateResource("check Session for root Runs", sessionID); err != nil {
		return false, err
	}
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (bool, error) {
		var found bool
		err := r.db.connection(ctx).QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM runs WHERE session_id = ? AND `+rootRunPredicate+`)`,
			sessionID,
		).Scan(&found)
		if err != nil {
			return false, fmt.Errorf("sqlite: check Session %q for root Runs: %w", sessionID, err)
		}
		return found, nil
	})
}

func (r *RunStore) ActiveRoot(ctx context.Context, sessionID identity.SessionID) (*runs.ActiveRoot, error) {
	const operation = "read active root Run"
	if err := validateResource(operation, sessionID); err != nil {
		return nil, err
	}
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (*runs.ActiveRoot, error) {
		var active runs.ActiveRoot
		var rawState string
		err := r.db.connection(ctx).QueryRowContext(ctx,
			`SELECT run_id, state FROM runs WHERE session_id = ? AND `+activeRootRunPredicate,
			sessionID,
		).Scan(&active.RunID, &rawState)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err == nil {
			active.State, err = parseRunState(rawState)
		}
		if err != nil {
			return nil, fmt.Errorf("sqlite: %s in Session %q: %w", operation, sessionID, err)
		}
		return &active, nil
	})
}

func (r *RunStore) SessionRunStates(ctx context.Context, sessionIDs []identity.SessionID) ([]sessions.RunState, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	args := make([]any, len(sessionIDs))
	for i, id := range sessionIDs {
		args[i] = id
	}
	selected := strings.TrimSuffix(strings.Repeat("(?), ", len(args)), ", ")
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]sessions.RunState, error) {
		rows, err := r.db.connection(ctx).QueryContext(ctx, `WITH selected(session_id) AS (VALUES `+selected+`),
			latest_roots(run_id) AS MATERIALIZED (
			  SELECT (
				SELECT root.run_id FROM runs AS root
				 WHERE root.session_id = selected.session_id AND root.`+rootRunPredicate+`
				 ORDER BY root.created_at DESC, root.run_id DESC LIMIT 1
			  ) FROM selected
			)
			SELECT DISTINCT session_id, state, '', '', 0 AS finished_at, '', ''
			  FROM runs
			 WHERE `+nonTerminalRunPredicate+` AND session_id IN (SELECT session_id FROM selected)
			UNION ALL
			SELECT latest.session_id, latest.state, latest.run_id, latest.outcome, latest.finished_at, '', ''
			  FROM latest_roots JOIN runs AS latest ON latest.run_id = latest_roots.run_id
			 WHERE latest.state = '`+string(rundomain.Finished)+`'
			UNION ALL
			SELECT child.session_id, child.state, child.run_id, child.outcome, child.finished_at, child.root_run_id,
				CASE WHEN json_type(launch.payload, '$.tool.arguments.summary') = 'text'
				     THEN json_extract(launch.payload, '$.tool.arguments.summary') ELSE '' END
			  FROM latest_roots JOIN runs AS child ON child.root_run_id = latest_roots.run_id
			  LEFT JOIN history_items AS launch ON launch.item_id = child.spawned_by_item_id
			 WHERE child.root_run_id != '' AND child.outcome IN (?, ?, ?)
			 ORDER BY finished_at DESC, 3 DESC`, append(args, runoutcome.Failed, runoutcome.TimedOut, runoutcome.Lost)...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: read Session Run states: %w", err)
		}
		defer rows.Close()
		var states []sessions.RunState
		for rows.Next() {
			var value sessions.RunState
			var state string
			var conclusion sessions.RootOutcome
			var rootRunID identity.RunID
			var taskLabel string
			var finishedAt int64
			if err := rows.Scan(&value.SessionID, &state, &conclusion.RunID, &conclusion.Type, &finishedAt, &rootRunID, &taskLabel); err != nil {
				return nil, fmt.Errorf("sqlite: read Session Run states: %w", err)
			}
			value.State, err = parseRunState(state)
			if err != nil {
				return nil, err
			}
			if value.State.IsTerminal() {
				if !conclusion.Type.Valid() {
					return nil, fmt.Errorf("sqlite: unknown Run outcome %q", conclusion.Type)
				}
				conclusion.FinishedAt = time.Unix(0, finishedAt).UTC()
				if rootRunID.IsZero() {
					value.Outcome = &conclusion
				} else {
					value.ChildFailure = &sessions.ChildFailure{
						RootOutcome: conclusion, RootRunID: rootRunID, TaskLabel: strings.TrimSpace(taskLabel),
					}
				}
			}
			states = append(states, value)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: read Session Run states: %w", err)
		}
		return states, nil
	})
}

func (r *RunStore) PageRuns(ctx context.Context, sessionID identity.SessionID, statuses []rundomain.State, includeDescendants bool, before *rundomain.PageAnchor, limit int) ([]rundomain.Run, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]rundomain.Run, error) {
		query := `SELECT ` + runColumns + `
		 FROM runs AS r
		 ` + runReadJoins
		var args []any
		var conditions []string
		if !includeDescendants {
			conditions = append(conditions, "r."+rootRunPredicate)
		}
		if !sessionID.IsZero() {
			conditions = append(conditions, `r.session_id = ?`)
			args = append(args, sessionID)
		}
		if len(statuses) > 0 {
			columns, err := stateColumns(statuses)
			if err != nil {
				return nil, fmt.Errorf("sqlite: page runs: %w", err)
			}
			conditions = append(conditions, `r.state IN (`+placeholders(len(columns))+`)`)
			args = append(args, columns...)
		}
		if before != nil {
			stamp := before.CreatedAt().UnixNano()
			conditions = append(conditions, `(r.created_at < ? OR (r.created_at = ? AND r.run_id < ?))`)
			args = append(args, stamp, stamp, before.RunID())
		}
		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, ` AND `)
		}
		query += ` ORDER BY r.created_at DESC, r.run_id DESC`
		if limit > 0 {
			query += ` LIMIT ?`
			args = append(args, limit)
		}
		rows, err := r.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: page runs: %w", err)
		}
		defer rows.Close()
		var out []rundomain.Run
		for rows.Next() {
			run, err := scanRun(rows)
			if err != nil {
				return nil, fmt.Errorf("sqlite: page runs: %w", err)
			}
			out = append(out, run)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: page runs: %w", err)
		}
		return out, nil
	})
}

func (r *RunStore) readRun(ctx context.Context, operation string, runID identity.RunID, scan func(scanRow) (rundomain.Run, error)) (rundomain.Run, bool, error) {
	return scopedPair(ctx, r.db.read, func(ctx context.Context) (rundomain.Run, bool, error) {
		if err := validateResource(operation, runID); err != nil {
			return rundomain.Run{}, false, err
		}
		row := r.db.connection(ctx).QueryRowContext(ctx, `SELECT `+runColumns+`
		 FROM runs AS r
		 `+runReadJoins+`
		 WHERE r.run_id = ?`, runID)
		run, err := scan(row)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return rundomain.Run{}, false, nil
		case err != nil:
			return rundomain.Run{}, false, fmt.Errorf("sqlite: %s %q: %w", operation, runID, err)
		}
		return run, true, nil
	})
}

func (r *RunStore) Run(ctx context.Context, runID identity.RunID) (rundomain.Run, bool, error) {
	return r.readRun(ctx, "read Run", runID, scanRun)
}

func (r *RunStore) CancellationTarget(ctx context.Context, runID identity.RunID) (runs.CancellationTarget, bool, error) {
	return scopedPair(ctx, r.db.read, func(ctx context.Context) (runs.CancellationTarget, bool, error) {
		target, found, err := r.Run(ctx, runID)
		if err != nil || !found {
			return runs.CancellationTarget{}, false, err
		}
		address := runs.CancellationTarget{Run: target, Root: target}
		if !target.Lineage().IsChild() {
			return address, true, nil
		}
		root, found, err := r.Run(ctx, target.Lineage().RootRunID())
		if err != nil {
			return runs.CancellationTarget{}, false, err
		}
		if !found {
			return runs.CancellationTarget{}, false, fmt.Errorf("sqlite: Run %q has no root Run %q", runID, target.Lineage().RootRunID())
		}
		address.Root = root
		if root.State() != rundomain.Running || target.State().IsTerminal() {
			return address, true, nil
		}
		err = r.db.connection(ctx).QueryRowContext(ctx, `
			SELECT member_id FROM child_run_start_reservations
			WHERE run_id = ? AND session_id = ? AND state = ?`,
			runID, target.SessionID(), runs.ChildRunStarted,
		).Scan(&address.MemberID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return runs.CancellationTarget{}, false, fmt.Errorf("sqlite: read admitted member for Run %q: %w", runID, err)
		}
		return address, true, nil
	})
}

func (r *RunStore) CompletedRunWork(ctx context.Context, sessionID identity.SessionID, rootRunID identity.RunID) (rundomain.CompletedWork, error) {
	const operation = "read completed Run work"
	if err := validateResource(operation, sessionID); err != nil {
		return rundomain.CompletedWork{}, err
	}
	if err := validateResource(operation, rootRunID); err != nil {
		return rundomain.CompletedWork{}, err
	}
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (rundomain.CompletedWork, error) {
		var work rundomain.CompletedWork
		var finished int64
		err := r.db.connection(ctx).QueryRowContext(ctx, `
		SELECT (
		    SELECT COUNT(DISTINCT attempt.call_id)
		      FROM tool_invocations AS attempt
		     WHERE attempt.session_id = root.session_id AND attempt.state = ?
		       AND attempt.run_id IN (
		           SELECT member.run_id FROM runs AS member
		            WHERE member.session_id = root.session_id
		              AND (member.run_id = root.run_id OR member.root_run_id = root.run_id)
		       )
		), EXISTS (
		    SELECT 1 FROM history_items AS item
		     WHERE item.session_id = root.session_id AND item.run_id = root.run_id
		       AND json_extract(item.payload, '$.kind') = ?
		), root.finished_at
		FROM runs AS root
		WHERE root.session_id = ? AND root.run_id = ? AND root.root_run_id = '' AND root.state = ? AND root.outcome = ?`,
			string(runs.ToolInvocationCompleted), string(transcript.Compaction), sessionID, rootRunID, string(rundomain.Finished), string(runoutcome.Completed),
		).Scan(&work.ToolCalls, &work.Compacted, &finished)
		if err != nil {
			return rundomain.CompletedWork{}, fmt.Errorf("sqlite: %s %q: %w", operation, rootRunID, err)
		}
		work.FinishedAt = time.Unix(0, finished).UTC()
		return work, nil
	})
}

func (r *RunStore) Tree(ctx context.Context, runID identity.RunID) ([]rundomain.Run, error) {
	return r.readTree(ctx, runID, "")
}

func (r *RunStore) readTree(ctx context.Context, runID identity.RunID, restriction string) ([]rundomain.Run, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]rundomain.Run, error) {
		if err := validateResource("read Run tree", runID); err != nil {
			return nil, err
		}
		rows, err := r.db.connection(ctx).QueryContext(ctx, `WITH target AS (
		    SELECT CASE WHEN root_run_id = '' THEN run_id ELSE root_run_id END AS tree_root_id
		      FROM runs
		     WHERE run_id = ?
		 )
		 SELECT `+runColumns+`
		 FROM runs AS r
		 CROSS JOIN target
		 `+runReadJoins+`
		 WHERE (r.run_id = target.tree_root_id OR r.root_run_id = target.tree_root_id)`+restriction, runID)
		if err != nil {
			return nil, fmt.Errorf("sqlite: read tree containing run %q: %w", runID, err)
		}
		defer rows.Close()
		var runs []rundomain.Run
		for rows.Next() {
			run, err := scanRun(rows)
			if err != nil {
				return nil, fmt.Errorf("sqlite: read tree containing run %q: %w", runID, err)
			}
			runs = append(runs, run)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: read tree containing run %q: %w", runID, err)
		}
		return runs, nil
	})
}

func (r *RunStore) RunsForItems(ctx context.Context, itemIDs []identity.ItemID) ([]rundomain.Run, error) {
	if len(itemIDs) == 0 {
		return nil, nil
	}
	filter, args := itemRunFilter(itemIDs)
	return r.runsWithAncestors(ctx, filter, args)
}

func (r *RunStore) SessionRecoveryRuns(ctx context.Context, sessionID identity.SessionID, itemIDs []identity.ItemID, failedChildren []identity.RunID) ([]rundomain.Run, error) {
	// The preceding root can provide a rollback checkpoint even when its Items are outside the window.
	const latestRootWithPredecessor = 2
	filter := `session_id = ? AND (state != ? OR run_id IN (
		SELECT run_id FROM runs WHERE session_id = ? AND ` + rootRunPredicate + `
		ORDER BY created_at DESC, run_id DESC LIMIT ?
	)`
	args := []any{sessionID, rundomain.Finished, sessionID, latestRootWithPredecessor}
	// A failure link needs its receipt even if the delegation's items precede the tail.
	if len(failedChildren) != 0 {
		filter += " OR run_id IN (" + placeholders(len(failedChildren)) + ")"
		for _, id := range failedChildren {
			args = append(args, id)
		}
	}
	if len(itemIDs) != 0 {
		items, values := itemRunFilter(itemIDs)
		filter += " OR (" + items + ")"
		args = append(args, values...)
	}
	return r.runsWithAncestors(ctx, filter+")", args)
}

func itemRunFilter(items []identity.ItemID) (string, []any) {
	values := placeholders(len(items))
	args := make([]any, len(items))
	for index, item := range items {
		args[index] = item
	}
	return `run_id IN (SELECT run_id FROM history_items WHERE item_id IN (` + values + `))
		OR spawned_by_item_id IN (` + values + `)`, slices.Concat(args, args)
}

func (r *RunStore) runsWithAncestors(ctx context.Context, filter string, args []any) ([]rundomain.Run, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]rundomain.Run, error) {
		rows, err := r.db.connection(ctx).QueryContext(ctx, `WITH RECURSIVE lineage(run_id, parent_run_id) AS (
			SELECT run_id, parent_run_id FROM runs
			 WHERE `+filter+`
			UNION
			SELECT parent.run_id, parent.parent_run_id
			  FROM runs AS parent
			  JOIN lineage AS child ON child.parent_run_id = parent.run_id
		)
		 SELECT `+runColumns+`
		 FROM runs AS r
		 `+runReadJoins+`
		 WHERE r.run_id IN (SELECT run_id FROM lineage)
		 ORDER BY r.created_at, r.run_id`, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: read runs with ancestors: %w", err)
		}
		defer rows.Close()
		var out []rundomain.Run
		for rows.Next() {
			run, err := scanRun(rows)
			if err != nil {
				return nil, fmt.Errorf("sqlite: read runs with ancestors: %w", err)
			}
			out = append(out, run)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: read runs with ancestors: %w", err)
		}
		return out, nil
	})
}

func (r *RunStore) ListRuns(ctx context.Context, sessionID identity.SessionID) ([]rundomain.Run, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]rundomain.Run, error) {
		if err := validateResource("list Session Runs", sessionID); err != nil {
			return nil, err
		}
		rows, err := r.db.connection(ctx).QueryContext(ctx, `SELECT `+runColumns+`
		 FROM runs AS r
		 `+runReadJoins+`
		 WHERE r.session_id = ? ORDER BY r.created_at, r.run_id`, sessionID)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list runs: %w", err)
		}
		defer rows.Close()
		var out []rundomain.Run
		for rows.Next() {
			run, err := scanRun(rows)
			if err != nil {
				return nil, fmt.Errorf("sqlite: list runs: %w", err)
			}
			out = append(out, run)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: list runs: %w", err)
		}
		return out, nil
	})
}

func stateColumns(statuses []rundomain.State) ([]any, error) {
	out := make([]any, 0, len(statuses))
	for _, status := range statuses {
		if !status.Valid() {
			return nil, fmt.Errorf("unknown run status %q", status)
		}
		out = append(out, string(status))
	}
	return out, nil
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

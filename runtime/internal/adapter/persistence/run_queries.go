package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

const runColumns = `r.run_id, r.session_id, r.spawned_by_item_id, r.parent_run_id, r.root_run_id,
	r.active_segment_id, r.outcome,
	r.provider, r.model, r.reasoning_effort, r.goal_incarnation_id, r.ending,
	r.steps, r.active_duration_ns, r.usage, r.context_tokens,
	r.capabilities, r.max_model_calls,r.generation,
	r.message_mark, r.created_at, r.finished_at, r.updated_at, i.root_run_id IS NOT NULL`
const runReadJoins = `LEFT JOIN interrupts AS i
		   ON i.root_run_id = CASE
		        WHEN r.root_run_id = '' THEN r.run_id
		        ELSE r.root_run_id
		      END`
const runCatalogOrder = "created_at DESC, run_id DESC"
const rootRunPredicate = `root_run_id = ''`
const nonTerminalRunPredicate = `state != '` + string(rundomain.Finished) + `'`
const activeRootRunPredicate = nonTerminalRunPredicate + ` AND ` + rootRunPredicate

// SQLite can otherwise choose the full Session history index for the generated state column.
const nonTerminalRuns = `runs INDEXED BY idx_runs_session_non_terminal WHERE ` + nonTerminalRunPredicate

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

// The launch item owns the task label. History rewrites remap that item
// together with its child, so a page never needs a separately stored label.
const runRecordJoins = runReadJoins + ` LEFT JOIN project_background_runs AS bg ON bg.run_id=r.run_id AND bg.retired_finished_at IS NULL `
const runRecordColumns = runColumns + `,
    coalesce(bg.project_id,''),coalesce(bg.installation_id,''),coalesce(bg.release_digest,''),coalesce(bg.contribution,''),coalesce(bg.contract,''),coalesce(bg.contract_digest,''),
    coalesce(bg.source_name,''),coalesce(bg.source_id,''),coalesce(bg.source_version,''),coalesce(bg.title,''),
    CASE WHEN i.root_run_id=r.run_id THEN i.version ELSE '' END,
    CASE WHEN i.root_run_id=r.run_id THEN json_array_length(i.pending, '$.interrupts') ELSE 0 END,
    (SELECT history_id FROM sessions WHERE id=r.session_id),
    (SELECT item_id FROM session_inputs WHERE run_id=r.run_id AND origin='` + string(transcript.UserInputOpening) + `'),
    COALESCE((SELECT trim(json_extract(payload, '$.tool.arguments.summary')) FROM history_items
        WHERE item_id=r.spawned_by_item_id AND json_type(payload, '$.tool.arguments.summary')='text'), '')`

func scanRunRecord(row scanRow, detail ...any) (sessions.RunRecord, error) {
	var v sessions.RunRecord
	var err error
	var source project.BackgroundSource
	var projectID string
	columns := []any{&projectID, &source.InstallationID, &source.Release, &source.Contribution, &source.Contract, &source.ContractDigest, &source.Name, &source.ID, &source.Version, &source.Title,
		&v.RequestVersion, &v.RequiredCount, &v.HistoryID, &v.OpeningItemID, &v.TaskLabel}
	v.Run, err = scanRunRow(row, requirePendingSet, append(columns, detail...)...)
	if err == nil && projectID != "" {
		source.ProjectID, err = identity.ParseProject(projectID)
		v.Background = &source
	}
	return v, err
}

func (r *RunStore) RunDetail(ctx context.Context, id identity.RunID) (sessions.RunDetail, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (sessions.RunDetail, error) {
		row := r.db.connection(ctx).QueryRowContext(ctx, `SELECT `+runRecordColumns+`, `+admittedModelCalls+`, root.max_model_calls
			FROM runs AS r `+runRecordJoins+`
			JOIN runs AS root ON root.run_id=coalesce(nullif(r.root_run_id,''),r.run_id)
			WHERE r.run_id=?`, id)
		var detail sessions.RunDetail
		var err error
		detail.RunRecord, err = scanRunRecord(row, &detail.LocalCallsUsed, &detail.CallLimit)
		if errors.Is(err, sql.ErrNoRows) {
			return sessions.RunDetail{}, runs.ErrRunNotFound
		}
		if err != nil {
			return sessions.RunDetail{}, err
		}
		detail.UnknownOutcomes, err = newTranscriptStore(r.db).UnknownOutcomes(ctx, detail.SessionID(), id)
		return detail, err
	})
}

func (r *RunStore) PageRuns(ctx context.Context, filter sessions.RunPageFilter, before *rundomain.PageAnchor, limit int) ([]sessions.RunRecord, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]sessions.RunRecord, error) {
		query := `SELECT ` + runRecordColumns + `
		 FROM runs AS r
		 ` + runRecordJoins
		var args []any
		var conditions []string
		if !filter.ParentRunID.IsZero() {
			conditions = append(conditions, "r.parent_run_id = ?")
			args = append(args, filter.ParentRunID)
		} else if !filter.IncludeChildren {
			conditions = append(conditions, "r."+rootRunPredicate)
		}
		if !filter.RootRunID.IsZero() {
			conditions = append(conditions, "((r.run_id = ? AND r.root_run_id='') OR r.root_run_id = ?)")
			args = append(args, filter.RootRunID, filter.RootRunID)
		}
		if !filter.SessionID.IsZero() {
			conditions = append(conditions, "r.session_id = ?")
			args = append(args, filter.SessionID)
		}
		if len(filter.Statuses) > 0 {
			columns, err := stateColumns(filter.Statuses)
			if err != nil {
				return nil, fmt.Errorf("sqlite: page runs: %w", err)
			}
			conditions = append(conditions, `r.state IN (`+placeholders(len(columns))+`)`)
			args = append(args, columns...)
		}
		if before != nil {
			conditions = append(conditions, `(r.created_at, r.run_id) < (?, ?)`)
			args = append(args, before.CreatedAt().UnixNano(), before.RunID())
		}
		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, ` AND `)
		}
		query += ` ORDER BY r.created_at DESC, r.run_id DESC LIMIT ?`
		args = append(args, limit)
		rows, err := r.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: page runs: %w", err)
		}
		defer rows.Close()
		var out []sessions.RunRecord
		for rows.Next() {
			run, err := scanRunRecord(rows)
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
		if err := r.db.connection(ctx).QueryRowContext(ctx, `SELECT history_id FROM sessions WHERE id=?`, target.SessionID()).Scan(&address.HistoryID); err != nil {
			return runs.CancellationTarget{}, false, err
		}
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
		 FROM target CROSS JOIN runs AS r
		 `+runReadJoins+`
		 WHERE (r.run_id = target.tree_root_id OR (r.root_run_id != '' AND r.root_run_id = target.tree_root_id))`+restriction, runID)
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

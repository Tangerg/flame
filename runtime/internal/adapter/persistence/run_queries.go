package persistence

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

const runColumns = `r.run_id, r.session_id, r.spawned_by_item_id, r.parent_run_id, r.root_run_id,
	r.active_segment_id,
	r.provider, r.model, r.reasoning_effort, r.goal_incarnation_id, r.ending,
	r.active_duration_ns,
	r.capabilities, r.max_model_calls,r.generation,
	r.message_mark, r.created_at, r.finished_at, r.updated_at, i.root_run_id IS NOT NULL`
const pendingRequestCount = `json_array_length(i.pending, '$.interrupts')`
const runReadJoins = `LEFT JOIN interrupts AS i
		   ON i.root_run_id = CASE
		        WHEN r.root_run_id = '' THEN r.run_id
		        ELSE r.root_run_id
		      END`
const runCatalogOrder = "created_at DESC, run_id DESC"
const rootRunPredicate = `root_run_id = ''`
const nonTerminalRunPredicate = `state != '` + string(run.Finished) + `'`
const activeRootRunPredicate = nonTerminalRunPredicate + ` AND ` + rootRunPredicate

// Filtering out idle sessions can make SQLite scan the full Run ID index
// instead of the partial index containing only open roots.
const activeRootIndex = "idx_runs_session_active"
const activeRoots = `SELECT session_id, run_id, active_segment_id FROM runs INDEXED BY ` + activeRootIndex + `
    WHERE ` + activeRootRunPredicate

func (r *RunStore) HasRootRun(ctx context.Context, sessionID identity.SessionID) (bool, error) {
	if err := validateResource("check session for root runs", sessionID); err != nil {
		return false, err
	}
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (bool, error) {
		var found bool
		err := r.db.connection(ctx).QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM runs WHERE session_id = ? AND `+rootRunPredicate+`)`,
			sessionID,
		).Scan(&found)
		if err != nil {
			return false, fmt.Errorf("persistence: check session %q for root runs: %w", sessionID, err)
		}
		return found, nil
	})
}

func (r *RunStore) ActiveRoot(ctx context.Context, sessionID identity.SessionID) (*runs.ActiveRoot, error) {
	const operation = "read active root run"
	if err := validateResource(operation, sessionID); err != nil {
		return nil, err
	}
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (*runs.ActiveRoot, error) {
		var active runs.ActiveRoot
		err := r.db.connection(ctx).QueryRowContext(ctx,
			`SELECT run_id, active_segment_id FROM (`+activeRoots+`) WHERE session_id = ?`, sessionID,
		).Scan(&active.ID, &active.SegmentID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("persistence: %s in session %q: %w", operation, sessionID, err)
		}
		return &active, nil
	})
}

// The launch item owns the task label. History rewrites remap that item
// together with its child, so a page never needs a separately stored label.
const runRecordJoins = runReadJoins + ` LEFT JOIN project_background_runs AS bg ON bg.run_id=r.run_id AND bg.retired_ending IS NULL `
const runRecordColumns = runColumns + `,
    coalesce(bg.project_id,''),coalesce(bg.installation_id,''),coalesce(bg.release_digest,''),coalesce(bg.contribution,''),coalesce(bg.contract,''),coalesce(bg.contract_digest,''),
    coalesce(bg.source_name,''),coalesce(bg.source_id,''),coalesce(bg.source_version,''),coalesce(bg.title,''),
    CASE WHEN i.root_run_id=r.run_id THEN i.version ELSE '' END,
    CASE WHEN i.root_run_id=r.run_id THEN ` + pendingRequestCount + ` ELSE 0 END,
    (SELECT history_id FROM sessions WHERE id=r.session_id),
    (SELECT item_id FROM session_inputs WHERE run_id=r.run_id AND origin='` + string(transcript.UserInputOpening) + `'),
    COALESCE((SELECT key FROM idempotency_records WHERE material_run_id=r.run_id
        AND operation='` + string(runs.CommandStartOpening) + `'), ''),
    COALESCE((SELECT trim(json_extract(payload, '$.tool.arguments.summary')) FROM history_items
        WHERE item_id=r.spawned_by_item_id AND json_type(payload, '$.tool.arguments.summary')='text'), '')`

// runRecords reads the Runs that clause picks, with what their model calls used.
func (db *database) runRecords(ctx context.Context, clause string, args ...any) ([]sessions.RunRecord, error) {
	var records []sessions.RunRecord
	if err := db.eachRow(ctx, `SELECT `+runRecordColumns+` FROM runs AS r `+runRecordJoins+` `+clause, args, func(row scanRow) error {
		record, err := scanRunRecord(row)
		records = append(records, record)
		return err
	}); err != nil {
		return nil, fmt.Errorf("persistence: read runs: %w", err)
	}
	ids := make([]identity.RunID, len(records))
	for i, record := range records {
		ids[i] = record.ID()
	}
	members, err := idList(ids)
	if err != nil {
		return nil, err
	}
	usage, err := db.runUsage(ctx, `r.run_id IN (SELECT value FROM json_each(?))`, members)
	if err != nil {
		return nil, err
	}
	for i := range records {
		records[i].Usage = usage[records[i].ID()]
	}
	return records, nil
}

func idList[ID identity.RunID | identity.ItemID](ids []ID) (string, error) {
	encoded, err := json.Marshal(ids)
	return string(encoded), err
}

func scanRunRecord(row scanRow) (sessions.RunRecord, error) {
	var v sessions.RunRecord
	var err error
	var source project.BackgroundSource
	var projectID, openingKey string
	v.Run, err = scanRunRow(row, requirePendingSet,
		&projectID, &source.InstallationID, &source.Release, &source.Contribution, &source.Contract, &source.ContractDigest, &source.Name, &source.ID, &source.Version, &source.Title,
		&v.RequestVersion, &v.RequiredCount, &v.HistoryID, &v.OpeningItemID, &openingKey, &v.TaskLabel)
	if err == nil && openingKey != "" && !v.OpeningItemID.IsZero() {
		v.OpeningKeyDigest = identity.OpeningKeyDigest(openingKey)
	}
	if err == nil && projectID != "" {
		source.ProjectID, err = identity.ParseProject(projectID)
		v.Background = &source
	}
	return v, err
}

func (r *RunStore) RunDetail(ctx context.Context, id identity.RunID) (sessions.RunDetail, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (sessions.RunDetail, error) {
		records, err := r.db.runRecords(ctx, `WHERE r.run_id=?`, id)
		if err != nil {
			return sessions.RunDetail{}, err
		}
		if len(records) == 0 {
			return sessions.RunDetail{}, runs.ErrNotFound
		}
		detail := sessions.RunDetail{RunRecord: records[0]}
		if err := r.db.connection(ctx).QueryRowContext(ctx, `SELECT `+treeModelCalls+`, root.max_model_calls
			FROM runs AS r JOIN runs AS root ON root.run_id=coalesce(nullif(r.root_run_id,''),r.run_id)
			WHERE r.run_id=?`, id).Scan(&detail.LocalCallsUsed, &detail.CallLimit); err != nil {
			return sessions.RunDetail{}, fmt.Errorf("persistence: read the model calls of a run tree: %w", err)
		}
		detail.UnknownOutcomes, err = newTranscriptStore(r.db).UnknownOutcomes(ctx, detail.SessionID(), id)
		return detail, err
	})
}

func (r *RunStore) PageRuns(ctx context.Context, filter sessions.RunPageFilter, before *run.PageAnchor, limit int) ([]sessions.RunRecord, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]sessions.RunRecord, error) {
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
				return nil, fmt.Errorf("persistence: page runs: %w", err)
			}
			conditions = append(conditions, `r.state IN (`+placeholders(len(columns))+`)`)
			args = append(args, columns...)
		}
		if before != nil {
			conditions = append(conditions, `(r.created_at, r.run_id) < (?, ?)`)
			args = append(args, before.CreatedAt().UnixNano(), before.RunID())
		}
		var clause string
		if len(conditions) > 0 {
			clause = `WHERE ` + strings.Join(conditions, ` AND `)
		}
		return r.db.runRecords(ctx, clause+` ORDER BY r.created_at DESC, r.run_id DESC LIMIT ?`, append(args, limit)...)
	})
}

// RunTrees reads the complete trees that members belong to, oldest first.
func (r *RunStore) RunTrees(ctx context.Context, members []identity.RunID) ([]sessions.RunRecord, error) {
	const roots = `(SELECT CASE WHEN root_run_id = '' THEN run_id ELSE root_run_id END FROM runs WHERE run_id IN (SELECT value FROM json_each(?1)))`
	list, err := idList(members)
	if err != nil {
		return nil, err
	}
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]sessions.RunRecord, error) {
		return r.db.runRecords(ctx, `WHERE r.run_id IN `+roots+` OR (r.root_run_id != '' AND r.root_run_id IN `+roots+`)
			ORDER BY r.created_at, r.run_id`, list)
	})
}

func (r *RunStore) readRun(ctx context.Context, operation string, runID identity.RunID, scan func(scanRow) (run.Run, error)) (run.Run, bool, error) {
	return scopedPair(ctx, r.db.read, func(ctx context.Context) (run.Run, bool, error) {
		if err := validateResource(operation, runID); err != nil {
			return run.Run{}, false, err
		}
		row := r.db.connection(ctx).QueryRowContext(ctx, `SELECT `+runColumns+`
		 FROM runs AS r
		 `+runReadJoins+`
		 WHERE r.run_id = ?`, runID)
		scanned, err := scan(row)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return run.Run{}, false, nil
		case err != nil:
			return run.Run{}, false, fmt.Errorf("persistence: %s %q: %w", operation, runID, err)
		}
		return scanned, true, nil
	})
}

func (r *RunStore) Run(ctx context.Context, runID identity.RunID) (run.Run, bool, error) {
	return r.readRun(ctx, "read run", runID, scanRun)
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
			return runs.CancellationTarget{}, false, fmt.Errorf("persistence: run %q has no root run %q", runID, target.Lineage().RootRunID())
		}
		address.Root = root
		if root.State() != run.Running || target.State().IsTerminal() {
			return address, true, nil
		}
		err = r.db.connection(ctx).QueryRowContext(ctx, `
			SELECT member_id FROM child_run_start_reservations
			WHERE run_id = ? AND session_id = ? AND outcome = ?`,
			runID, target.SessionID(), runs.ChildRunStarted,
		).Scan(&address.MemberID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return runs.CancellationTarget{}, false, fmt.Errorf("persistence: read admitted member for run %q: %w", runID, err)
		}
		return address, true, nil
	})
}

func (r *RunStore) Tree(ctx context.Context, runID identity.RunID) ([]run.Run, error) {
	const containingRoot = `SELECT CASE WHEN root_run_id = '' THEN run_id ELSE root_run_id END AS tree_root_id
		FROM runs WHERE run_id = ?`
	return r.readTree(ctx, runID, containingRoot, requirePendingSet)
}

func (r *RunStore) readTree(ctx context.Context, runID identity.RunID, target string, policy pendingReadPolicy) ([]run.Run, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]run.Run, error) {
		if err := validateResource("read run tree", runID); err != nil {
			return nil, err
		}
		rows, err := r.db.connection(ctx).QueryContext(ctx, `WITH target AS (`+target+`)
		 SELECT `+runColumns+`
		 FROM target CROSS JOIN runs AS r
		 `+runReadJoins+`
		 WHERE (r.run_id = target.tree_root_id OR (r.root_run_id != '' AND r.root_run_id = target.tree_root_id))`, runID)
		if err != nil {
			return nil, fmt.Errorf("persistence: read tree containing run %q: %w", runID, err)
		}
		defer rows.Close()
		var members []run.Run
		for rows.Next() {
			scanned, err := scanRunRow(rows, policy)
			if err != nil {
				return nil, fmt.Errorf("persistence: read tree containing run %q: %w", runID, err)
			}
			members = append(members, scanned)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("persistence: read tree containing run %q: %w", runID, err)
		}
		return members, nil
	})
}

func (r *RunStore) ListRuns(ctx context.Context, sessionID identity.SessionID) ([]run.Run, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]run.Run, error) {
		if err := validateResource("list session runs", sessionID); err != nil {
			return nil, err
		}
		rows, err := r.db.connection(ctx).QueryContext(ctx, `SELECT `+runColumns+`
		 FROM runs AS r
		 `+runReadJoins+`
		 WHERE r.session_id = ? ORDER BY r.created_at, r.run_id`, sessionID)
		if err != nil {
			return nil, fmt.Errorf("persistence: list runs: %w", err)
		}
		defer rows.Close()
		var out []run.Run
		for rows.Next() {
			scanned, err := scanRun(rows)
			if err != nil {
				return nil, fmt.Errorf("persistence: list runs: %w", err)
			}
			out = append(out, scanned)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("persistence: list runs: %w", err)
		}
		return out, nil
	})
}

// History returns the Runs of a Session with what their model calls used.
func (r *RunStore) History(ctx context.Context, sessionID identity.SessionID) ([]sessions.HistoryRun, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) ([]sessions.HistoryRun, error) {
		values, err := r.ListRuns(ctx, sessionID)
		if err != nil {
			return nil, err
		}
		usage, err := r.db.runUsage(ctx, `r.session_id = ?`, sessionID)
		if err != nil {
			return nil, err
		}
		history := make([]sessions.HistoryRun, len(values))
		for i, value := range values {
			history[i] = sessions.HistoryRun{Run: value, Usage: usage[value.ID()]}
		}
		return history, nil
	})
}

func stateColumns(statuses []run.State) ([]any, error) {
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

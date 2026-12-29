package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

type ModelCallStore struct{ db *database }

func newModelCallStore(db *database) *ModelCallStore { return &ModelCallStore{db: db} }

// Only a root owns a shared budget. Reading a finished child never counts later
// sibling calls.
const treeModelCalls = `(
SELECT COUNT(*) FROM visible_model_calls AS made
WHERE made.run_id IN (
	SELECT r.run_id
	UNION ALL
	SELECT child.run_id FROM runs AS child
	WHERE child.root_run_id = r.run_id AND child.root_run_id != ''
)
)`

// Budget follows any member to its original root, including after a restart.
// Inside Start the read shares the writer's transaction with the new call.
func (s *ModelCallStore) Budget(ctx context.Context, member identity.RunID) (modelcall.Budget, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (modelcall.Budget, error) {
		var budget modelcall.Budget
		err := s.db.connection(ctx).QueryRowContext(ctx, `
			SELECT r.max_model_calls, CASE WHEN r.max_model_calls > 0 THEN `+treeModelCalls+` ELSE 0 END
			FROM runs AS member
			JOIN runs AS r ON r.run_id = COALESCE(NULLIF(member.root_run_id, ''), member.run_id)
			WHERE member.run_id = ?`, member).Scan(&budget.Limit, &budget.Used)
		if err != nil {
			return modelcall.Budget{}, fmt.Errorf("persistence: read the model call budget: %w", err)
		}
		return budget, nil
	})
}

func (s *ModelCallStore) Start(ctx context.Context, call modelcall.Call, request modelcall.Request) error {
	if err := call.Validate(); err != nil {
		return err
	}
	// The request leaves the process as soon as this returns, so its record
	// cannot wait for an enclosing transaction.
	return s.db.independent(ctx, func(ctx context.Context) error {
		var sessionID, runID, document any
		if !call.RunID.IsZero() {
			budget, err := s.Budget(ctx, call.RunID)
			if err != nil {
				return err
			}
			if budget.Exhausted() {
				return &run.FailureError{Kind: run.FailureModelCallLimit, Err: fmt.Errorf("model call limit of %d reached for this run tree", budget.Limit)}
			}
			runID = call.RunID
		}
		if !call.SessionID.IsZero() {
			sessionID, document = call.SessionID, request.JSON().String()
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO model_calls(
			id, kind, use, origin, provider, model, reasoning_effort, session_id, run_id, project_id, started_at, state, request)
			SELECT ?, ?, ?, ?, ?, ?, ?, owner.session_id, owner.run_id,
				(SELECT project_id FROM sessions WHERE id = owner.session_id), ?, ?, ?
			FROM (SELECT ? AS session_id, ? AS run_id) AS owner
			WHERE (owner.session_id IS NULL OR EXISTS (SELECT 1 FROM sessions WHERE id = owner.session_id))
			  AND (owner.run_id IS NULL OR EXISTS (
				SELECT 1 FROM runs WHERE run_id = owner.run_id AND session_id = owner.session_id AND state = ?))`,
			call.ID, call.Kind, call.Use, call.Origin, call.Selection.Provider(), call.Selection.Model(), call.Selection.ReasoningEffort(),
			call.StartedAt.UTC().UnixNano(), modelcall.Started, document, sessionID, runID, string(run.Running))
		if err != nil {
			return fmt.Errorf("persistence: start model call %q: %w", call.ID, err)
		}
		if admitted, err := rowsAffected(result); err != nil {
			return err
		} else if !admitted {
			return fmt.Errorf("persistence: model call %q needs its session and a running run", call.ID)
		}
		return nil
	})
}

func (s *ModelCallStore) Settle(ctx context.Context, call modelcall.Call, outcome modelcall.Outcome) error {
	record, response, err := call.Settle(outcome)
	if err != nil {
		return err
	}
	var usage chat.Usage
	var input, output *int64
	if record.Usage != nil {
		usage = *record.Usage
		input, output = &usage.InputTokens, &usage.OutputTokens
	}
	var document *string
	if response.String() != "" {
		document = new(response.String())
	}
	return s.end(ctx, call.ID, `UPDATE model_calls SET state = ?, finished_at = ?, first_output_ns = ?, served_model = ?,
		input_tokens = ?, output_tokens = ?, reasoning_tokens = ?, cache_read_tokens = ?, cache_write_tokens = ?, cost_nano_usd = ?,
		response = CASE WHEN request IS NOT NULL THEN ? END,
		failure = CASE WHEN request IS NOT NULL THEN ? ELSE '' END`,
		record.State, record.FinishedAt.UTC().UnixNano(), record.FirstOutput, record.ServedModel,
		input, output, usage.ReasoningTokens, usage.CacheReadInputTokens, usage.CacheWriteInputTokens, record.Cost.OptionalNanoUSD(),
		document, record.Failure)
}

// Discard forgets a call that never left the process.
func (s *ModelCallStore) Discard(ctx context.Context, call modelcall.Call) error {
	return s.end(ctx, call.ID, `DELETE FROM model_calls`)
}

func (s *ModelCallStore) end(ctx context.Context, id, statement string, args ...any) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		result, err := s.db.connection(ctx).ExecContext(ctx, statement+` WHERE id = ? AND state = ?`, append(args, id, modelcall.Started)...)
		if err != nil {
			return fmt.Errorf("persistence: end model call %q: %w", id, err)
		}
		open, err := rowsAffected(result)
		if err == nil && !open {
			err = fmt.Errorf("persistence: model call %q is no longer open", id)
		}
		return err
	})
}

// SettleInterrupted ends the calls whose process stopped before their answer
// was recorded.
func (s *ModelCallStore) SettleInterrupted(ctx context.Context, at time.Time) error {
	if err := instant.Validate(at); err != nil {
		return err
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		return s.db.abandonModelCalls(ctx, at, "the Runtime stopped before the answer was recorded", `TRUE`)
	})
}

// abandonModelCalls ends the selected calls that are still open, because their
// answer can no longer be recorded.
func (db *database) abandonModelCalls(ctx context.Context, at time.Time, reason, selection string, args ...any) error {
	_, err := db.connection(ctx).ExecContext(ctx, `UPDATE model_calls SET state = ?, finished_at = MAX(started_at, ?),
		failure = CASE WHEN request IS NOT NULL THEN ? ELSE '' END
		WHERE finished_at IS NULL AND `+selection, append([]any{modelcall.Unknown, at.UTC().UnixNano(), reason}, args...)...)
	if err != nil {
		return fmt.Errorf("persistence: end open model calls: %w", err)
	}
	return nil
}

const callResultColumns = `m.state, m.served_model, m.input_tokens, m.output_tokens, m.reasoning_tokens, m.cache_read_tokens, m.cache_write_tokens, m.cost_nano_usd`

type callResultRow struct {
	state, servedModel string
	input, output      *int64
	usage              chat.Usage
	costNanoUSD        *int64
}

func (r *callResultRow) columns() []any {
	return []any{&r.state, &r.servedModel, &r.input, &r.output, &r.usage.ReasoningTokens, &r.usage.CacheReadInputTokens, &r.usage.CacheWriteInputTokens, &r.costNanoUSD}
}

func (r *callResultRow) result() (modelcall.Result, error) {
	result := modelcall.Result{State: modelcall.State(r.state), ServedModel: r.servedModel}
	if r.input != nil && r.output != nil {
		r.usage.InputTokens, r.usage.OutputTokens = *r.input, *r.output
		result.Usage = &r.usage
	}
	var err error
	result.Cost, err = modelcall.RestoreCost(r.costNanoUSD)
	return result, err
}

const modelCallColumns = `m.id, m.kind, m.use, m.origin, m.provider, m.model, m.reasoning_effort,
	COALESCE(m.session_id, ''), COALESCE(m.run_id, ''), COALESCE(m.project_id, ''),
	m.started_at, m.finished_at, m.first_output_ns, m.failure, ` + callResultColumns

func scanModelCall(row scanRow, further ...any) (modelcall.Record, error) {
	var record modelcall.Record
	var result callResultRow
	var provider, model, effort string
	var startedAt int64
	var finishedAt, firstOutput sql.NullInt64
	columns := []any{&record.ID, &record.Kind, &record.Use, &record.Origin, &provider, &model, &effort,
		&record.SessionID, &record.RunID, &record.ProjectID, &startedAt, &finishedAt, &firstOutput, &record.Failure}
	if err := row.Scan(slices.Concat(columns, result.columns(), further)...); err != nil {
		return modelcall.Record{}, fmt.Errorf("persistence: scan model call: %w", err)
	}
	var err error
	if record.Selection, err = flamemodel.NewWithReasoningEffort(provider, model, effort); err != nil {
		return modelcall.Record{}, fmt.Errorf("persistence: model call %q: %w", record.ID, err)
	}
	if record.Result, err = result.result(); err != nil {
		return modelcall.Record{}, fmt.Errorf("persistence: model call %q: %w", record.ID, err)
	}
	record.StartedAt = time.Unix(0, startedAt).UTC()
	if finishedAt.Valid {
		record.FinishedAt = time.Unix(0, finishedAt.Int64).UTC()
	}
	if firstOutput.Valid {
		record.FirstOutput = new(time.Duration(firstOutput.Int64))
	}
	if err := record.Validate(); err != nil {
		return modelcall.Record{}, fmt.Errorf("persistence: model call %q: %w", record.ID, err)
	}
	return record, nil
}

func (s *ModelCallStore) visit(ctx context.Context, query string, args []any, yield func(modelcall.Record) error) error {
	err := s.db.eachRow(ctx, query, args, func(row scanRow) error {
		record, err := scanModelCall(row)
		if err != nil {
			return err
		}
		return yield(record)
	})
	if err != nil {
		return fmt.Errorf("persistence: read model calls: %w", err)
	}
	return nil
}

func (s *ModelCallStore) Visit(ctx context.Context, sessionID identity.SessionID, since, until time.Time, yield func(modelcall.Record) error) error {
	if err := instant.Validate(since, until); err != nil {
		return err
	}
	query := `SELECT ` + modelCallColumns + ` FROM model_calls AS m WHERE m.started_at < ?`
	args := []any{until.UTC().UnixNano()}
	if !sessionID.IsZero() {
		query += ` AND m.session_id = ?`
		args = append(args, sessionID)
	}
	if !since.IsZero() {
		query += ` AND m.started_at >= ?`
		args = append(args, since.UTC().UnixNano())
	}
	return s.db.read(ctx, func(ctx context.Context) error {
		return s.visit(ctx, query+` ORDER BY m.started_at, m.id`, args, yield)
	})
}

func (s *ModelCallStore) Get(ctx context.Context, id string) (sessions.ModelCall, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (sessions.ModelCall, bool, error) {
		var call sessions.ModelCall
		var request string
		var response sql.NullString
		row := s.db.connection(ctx).QueryRowContext(ctx, `SELECT `+modelCallColumns+`, m.request, m.response FROM visible_model_calls AS m WHERE m.id = ?`, id)
		record, err := scanModelCall(row, &request, &response)
		if errors.Is(err, sql.ErrNoRows) {
			return call, false, nil
		}
		if err != nil {
			return call, false, err
		}
		call.Record = record
		call.Exchange.Request, err = framevalue.ParseJSON([]byte(request))
		if err == nil && response.Valid {
			call.Exchange.Response, err = framevalue.ParseJSON([]byte(response.String))
		}
		if err != nil {
			return call, false, fmt.Errorf("persistence: read the exchange of model call %q: %w", id, err)
		}
		return call, true, nil
	})
}

package persistence

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
)

type ModelCallStore struct{ db *database }

func newModelCallStore(db *database) *ModelCallStore { return &ModelCallStore{db: db} }

// Only a root owns a shared budget.
const treeModelCalls = `(
SELECT COUNT(*) FROM visible_model_calls AS made
WHERE made.run_id IN (SELECT run_id FROM runs WHERE root_run_id = r.run_id)
)`

// Budget follows any member to its original root, including after a restart.
// Inside Start the read shares the writer's transaction with the new call.
func (s *ModelCallStore) Budget(ctx context.Context, member identity.RunID) (modelcall.Budget, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (modelcall.Budget, error) {
		var budget modelcall.Budget
		err := s.db.connection(ctx).QueryRowContext(ctx, `
			SELECT r.max_model_calls, CASE WHEN r.max_model_calls > 0 THEN `+treeModelCalls+` ELSE 0 END
			FROM runs AS member
			JOIN runs AS r ON r.run_id = member.root_run_id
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

func selectModelCall(view sessions.CallView) string {
	failure, request, response := "''", "NULL", "NULL"
	if view == sessions.CallExchange {
		failure = "failure"
	}
	if view == sessions.CallRequest || view == sessions.CallExchange {
		request = "CASE WHEN kind='" + string(modelcall.Chat) + "' THEN request END"
	}
	if view == sessions.CallResponse || view == sessions.CallExchange {
		response = "CASE WHEN kind='" + string(modelcall.Chat) + "' THEN response END"
	}
	return `SELECT id,kind,use,origin,provider,model,reasoning_effort,
     session_id,run_id,project_id,
     started_at,finished_at,first_output_ns,` + failure + `,state,served_model,
     input_tokens,output_tokens,reasoning_tokens,cache_read_tokens,cache_write_tokens,
     cost_nano_usd,` + request + `,` + response + ` FROM visible_model_calls m`
}

func (s *ModelCallStore) Get(ctx context.Context, sessionID identity.SessionID, id string, view sessions.CallView) (sessions.ModelCall, bool, error) {
	return s.find(ctx, view, `session_id=? AND id=?`, sessionID, id)
}

// LastInteraction is the last request of the Session's own Runs whose size is
// known. A Session that has no answer yet gives the one it is waiting for.
func (s *ModelCallStore) LastInteraction(ctx context.Context, sessionID identity.SessionID) (sessions.ModelCall, bool, error) {
	return s.find(ctx, sessions.CallRequest, `seq = (SELECT seq FROM visible_model_calls WHERE session_id = ? AND use = ? AND kind = ?
		AND run_id IN (SELECT run_id FROM runs WHERE `+rootRunPredicate+`)
		ORDER BY input_tokens IS NULL, seq DESC LIMIT 1)`, sessionID, flamemodel.Interaction, modelcall.Chat)
}

func (s *ModelCallStore) find(ctx context.Context, view sessions.CallView, selection string, args ...any) (sessions.ModelCall, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (sessions.ModelCall, bool, error) {
		call, err := scanModelCall(s.db.connection(ctx).QueryRowContext(ctx, selectModelCall(view)+` WHERE `+selection, args...))
		if errors.Is(err, sql.ErrNoRows) {
			return sessions.ModelCall{}, false, nil
		}
		return call, err == nil, err
	})
}

func scanModelCall(row scanRow) (sessions.ModelCall, error) {
	var call sessions.ModelCall
	var provider, model, effort string
	var request, response []byte
	var started int64
	var finished, input, output, cost *int64
	var usage chat.Usage
	err := row.Scan(&call.ID, &call.Kind, &call.Use, &call.Origin, &provider, &model, &effort,
		&call.SessionID, &call.RunID, &call.ProjectID,
		&started, &finished, &call.FirstOutput, &call.Failure, &call.State, &call.ServedModel,
		&input, &output, &usage.ReasoningTokens, &usage.CacheReadInputTokens, &usage.CacheWriteInputTokens,
		&cost, &request, &response)
	if err != nil {
		return sessions.ModelCall{}, fmt.Errorf("persistence: read model call: %w", err)
	}
	call.StartedAt = time.Unix(0, started).UTC()
	if finished != nil {
		call.FinishedAt = time.Unix(0, *finished).UTC()
	}
	if input != nil && output != nil {
		usage.InputTokens, usage.OutputTokens = *input, *output
		call.Usage = &usage
	}
	if call.Selection, err = flamemodel.NewWithReasoningEffort(provider, model, effort); err != nil {
		return sessions.ModelCall{}, fmt.Errorf("persistence: model call %q: %w", call.ID, err)
	}
	if call.Cost, err = modelcall.RestoreCost(cost); err != nil {
		return sessions.ModelCall{}, fmt.Errorf("persistence: model call %q: %w", call.ID, err)
	}
	if err := call.Validate(); err != nil {
		return sessions.ModelCall{}, fmt.Errorf("persistence: model call %q: %w", call.ID, err)
	}
	if request != nil {
		call.Request = new(chat.Request)
		if err := json.Unmarshal(request, call.Request); err != nil {
			return sessions.ModelCall{}, fmt.Errorf("persistence: model call %q request: %w", call.ID, err)
		}
	}
	if response != nil {
		call.Response = new(chat.Response)
		if err := json.Unmarshal(response, call.Response); err != nil {
			return sessions.ModelCall{}, fmt.Errorf("persistence: model call %q response: %w", call.ID, err)
		}
	}
	return call, nil
}

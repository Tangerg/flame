package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Count physical dispatches for the selected Run. Only a root owns a
// shared budget. Reading a finished child never counts later sibling calls.
const admittedModelCalls = `(
SELECT COUNT(*)
FROM visible_model_attempts AS recorded
WHERE recorded.run_id IN (
	SELECT r.run_id
	UNION ALL
	SELECT child.run_id FROM runs AS child
	WHERE child.root_run_id = r.run_id AND child.root_run_id != ''
)
)`

const endpointObservationColumns = `call_id,started_at,endpoint_json,state,finished_at,outcome_evidence,endpoint_failure,COALESCE(run_id,''),COALESCE(segment_id,''),endpoint_cost_nano_usd,COALESCE(endpoint_project_id,'')`

type storedEndpointInvocation struct {
	ID        string                `json:"id"`
	Kind      modelref.EndpointKind `json:"kind"`
	Caller    framecall.Invocation  `json:"caller"`
	Provider  string                `json:"provider"`
	Model     string                `json:"model"`
	SessionID identity.SessionID    `json:"sessionId,omitzero"`
	Request   framevalue.JSON       `json:"request,omitzero"`
	Embedding framevalue.JSON       `json:"embedding,omitzero"`
	StartedAt time.Time             `json:"startedAt"`
}

func storeEndpointInvocation(value modelref.EndpointInvocation) storedEndpointInvocation {
	stored := storedEndpointInvocation{ID: value.ID, Kind: value.Kind(), Caller: value.Caller, Provider: value.Provider, Model: value.Model, SessionID: value.SessionID, StartedAt: value.StartedAt}
	switch value.Kind() {
	case modelref.EndpointChat:
		stored.Request = value.Request.JSON()
	case modelref.EndpointEmbedding:
		stored.Embedding = value.Request.JSON()
	}
	return stored
}

func (s storedEndpointInvocation) invocation() (modelref.EndpointInvocation, error) {
	var document framevalue.JSON
	switch {
	case s.Kind == modelref.EndpointChat && s.Embedding.String() == "":
		document = s.Request
	case s.Kind == modelref.EndpointEmbedding && s.Request.String() == "":
		document = s.Embedding
	default:
		return modelref.EndpointInvocation{}, errors.New("sqlite: stored endpoint request does not match its kind")
	}
	request, err := modelref.RestoreEndpointRequest(s.Kind, document)
	if err != nil {
		return modelref.EndpointInvocation{}, err
	}
	return modelref.EndpointInvocation{
		ID: s.ID, Caller: s.Caller, Provider: s.Provider, Model: s.Model,
		SessionID: s.SessionID, StartedAt: s.StartedAt, Request: request,
	}, nil
}

func encodeEndpointInvocation(value modelref.EndpointInvocation) (framevalue.JSON, error) {
	data, err := encodeStoredJSON(storeEndpointInvocation(value))
	if err != nil {
		return framevalue.JSON{}, err
	}
	return framevalue.ParseJSON(data)
}

func encodeEndpointOutcome(outcome modelref.EndpointOutcome) (*string, error) {
	var response any
	switch known := outcome.Response.(type) {
	case nil:
		return nil, nil
	case modelref.ChatEndpointResponse:
		response = known.Chat
	case modelref.EmbeddingEndpointResponse:
		response = known.Embedding
	}
	data, err := encodeStoredJSON(response)
	if err != nil {
		return nil, err
	}
	value, err := framevalue.ParseJSON(data)
	if err != nil {
		return nil, err
	}
	return new(value.String()), nil
}

func (m *ModelInvocationStore) StartEndpointInvocation(ctx context.Context, invocation modelref.EndpointInvocation, ownerCallID string) error {
	// An endpoint can leave the process as soon as this admission returns.
	// The counted reservation must commit, or roll back, in this transaction.
	return m.db.independent(ctx, func(ctx context.Context) error {
		if err := invocation.Validate(); err != nil {
			return err
		}
		if err := instant.Validate(invocation.StartedAt); err != nil {
			return err
		}
		encoded, err := encodeEndpointInvocation(invocation)
		if err != nil {
			return err
		}
		var session any
		if !invocation.SessionID.IsZero() {
			session = invocation.SessionID
		}
		scope := `SELECT ? session_id, NULL run_id, NULL segment_id`
		args := []any{session}
		if ownerCallID != "" {
			if err := runs.ValidateInvocation(ownerCallID); err != nil {
				return err
			}
			if invocation.SessionID.IsZero() {
				return errors.New("sqlite: endpoint execution owner requires its captured Session")
			}
			scope = `SELECT owner.session_id, owner.run_id, owner.segment_id FROM (
			SELECT session_id,run_id,segment_id,started_at FROM model_invocations
			WHERE call_id=? AND state=?
			UNION ALL SELECT session_id,run_id,segment_id,started_at FROM tool_invocations
			WHERE call_id=? AND state=?
		) owner JOIN runs ON runs.run_id=owner.run_id
		WHERE runs.state=? AND runs.active_segment_id=owner.segment_id AND owner.started_at<=?`
			args = []any{ownerCallID, string(modelref.InvocationStarted), ownerCallID, string(runs.ToolInvocationStarted), string(rundomain.Running), invocation.StartedAt.UTC().UnixNano()}
		}
		query := `INSERT INTO model_attempts(call_id,caller_id,origin,provider,model,session_id,run_id,segment_id,state,started_at,endpoint_json,open_digest,endpoint_project_id)
 SELECT ?,?,?,?,?,scope.session_id,scope.run_id,scope.segment_id,?,?,?,?,(SELECT project_id FROM sessions WHERE id=scope.session_id) FROM (` + scope + `) scope
 WHERE (scope.session_id IS NULL OR EXISTS(SELECT 1 FROM sessions WHERE id=scope.session_id))
 AND (? IS NULL OR scope.session_id=?)
 AND NOT EXISTS(SELECT 1 FROM model_invocations WHERE call_id=? AND call_id!=?)
 AND NOT EXISTS(SELECT 1 FROM tool_invocations WHERE call_id=?)`
		parameters := []any{invocation.ID, invocation.Caller.ID, invocation.Caller.Origin, invocation.Provider, invocation.Model, modelref.InvocationStarted, invocation.StartedAt.UTC().UnixNano(), encoded.String(), encoded.Digest().String()}
		parameters = append(parameters, args...)
		parameters = append(parameters, session, session, invocation.Caller.ID, ownerCallID, invocation.Caller.ID)
		result, err := m.db.connection(ctx).ExecContext(ctx, query, parameters...)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return errors.New("sqlite: endpoint has no matching active execution owner or Session")
		}
		if ownerCallID == "" {
			return nil
		}
		var limit int64
		var admitted int64
		err = m.db.connection(ctx).QueryRowContext(ctx, `
			SELECT r.max_model_calls, CASE WHEN r.max_model_calls > 0 THEN `+admittedModelCalls+` ELSE 0 END
			FROM visible_model_attempts AS admitted
			JOIN runs AS member ON member.run_id = admitted.run_id
			JOIN runs AS r ON r.run_id = COALESCE(NULLIF(member.root_run_id, ''), member.run_id)
			WHERE admitted.call_id = ?`, invocation.ID).Scan(&limit, &admitted)
		if err != nil {
			return fmt.Errorf("sqlite: inspect endpoint admission against Run limit: %w", err)
		}
		if admitted > limit {
			return &rundomain.FailureError{Kind: rundomain.FailureModelCallLimit, Err: fmt.Errorf("model call limit of %d reached for this Run tree", limit)}
		}
		return nil
	})
}

func (m *ModelInvocationStore) SettleEndpointInvocation(ctx context.Context, invocation modelref.EndpointInvocation, outcome modelref.EndpointOutcome) error {
	return m.db.write(ctx, func(ctx context.Context) error {
		usage, err := outcome.Usage(invocation)
		if err != nil {
			return err
		}
		response, err := encodeEndpointOutcome(outcome)
		if err != nil {
			return err
		}
		var tokens *string
		if usage.Tokens != nil {
			raw, err := encodeStoredJSON(usage.Tokens)
			if err != nil {
				return err
			}
			tokens = new(string(raw))
		}
		return m.finishOpenEndpoint(ctx, invocation, `UPDATE model_attempts
		SET model=?,tokens=?,state=?,finished_at=?,open_digest=NULL,
		    outcome_evidence=CASE WHEN endpoint_json IS NOT NULL THEN ? END,
		    endpoint_failure=CASE WHEN endpoint_json IS NOT NULL THEN ? ELSE '' END,
		    endpoint_cost_nano_usd=?`,
			usage.Model.Model(), tokens, usage.State, outcome.FinishedAt.UTC().UnixNano(), response, outcome.Failure, outcome.Cost.OptionalNanoUSD())
	})
}

func (m *ModelInvocationStore) DiscardUnexecutedEndpoint(ctx context.Context, invocation modelref.EndpointInvocation) error {
	if err := invocation.Validate(); err != nil {
		return err
	}
	return m.db.write(ctx, func(ctx context.Context) error {
		return m.finishOpenEndpoint(ctx, invocation, `DELETE FROM model_attempts`)
	})
}

func (m *ModelInvocationStore) finishOpenEndpoint(ctx context.Context, invocation modelref.EndpointInvocation, statement string, args ...any) error {
	encoded, err := encodeEndpointInvocation(invocation)
	if err != nil {
		return err
	}
	// History retirement can remove the input before this attempt settles.
	// Its open digest still restricts settlement to the exact admitted request.
	args = append(args, invocation.ID, modelref.InvocationStarted, invocation.StartedAt.UTC().UnixNano(), encoded.Digest().String())
	result, err := m.db.connection(ctx).ExecContext(ctx, statement+`
	WHERE call_id=? AND state=? AND started_at=? AND open_digest=?`, args...)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return errors.New("sqlite: endpoint observation is no longer open")
	}
	return nil
}

func (m *ModelInvocationStore) collectEndpointObservations(ctx context.Context, query string, args ...any) ([]modelref.EndpointObservation, error) {
	rows, err := m.db.connection(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []modelref.EndpointObservation{}
	for rows.Next() {
		value, err := scanEndpointObservation(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func scanEndpointObservation(row scanRow) (modelref.EndpointObservation, error) {
	var err error
	var value modelref.EndpointRecord
	var encoded string
	var id string
	var startedAt int64
	var finishedAt *int64
	var response *string
	var costNanoUSD *int64
	if err := row.Scan(&id, &startedAt, &encoded, &value.State, &finishedAt, &response, &value.Failure, &value.RunID, &value.SegmentID, &costNanoUSD, &value.ProjectID); err != nil {
		return modelref.EndpointObservation{}, err
	}
	if value.Cost, err = accounting.CostFromOptionalNanoUSD(costNanoUSD); err != nil {
		return modelref.EndpointObservation{}, fmt.Errorf("sqlite: decode model invocation cost: %w", err)
	}
	var admission storedEndpointInvocation
	if err := decodeStoredJSON([]byte(encoded), &admission); err != nil {
		return modelref.EndpointObservation{}, err
	}
	if value.Invocation, err = admission.invocation(); err != nil {
		return modelref.EndpointObservation{}, err
	}
	if value.Invocation.ID != id || value.Invocation.StartedAt.UTC().UnixNano() != startedAt {
		return modelref.EndpointObservation{}, errors.New("sqlite: endpoint observation identity differs from its row")
	}
	if response != nil {
		value.ResponseJSON, err = framevalue.ParseJSON([]byte(*response))
		if err != nil {
			return modelref.EndpointObservation{}, err
		}
	}
	if finishedAt != nil {
		value.FinishedAt = time.Unix(0, *finishedAt).UTC()
	}
	return modelref.RestoreEndpointObservation(value)
}

func (m *ModelInvocationStore) RecoverInterruptedEndpoints(ctx context.Context, settledAt time.Time) error {
	return m.db.write(ctx, func(ctx context.Context) error {
		if err := instant.Validate(settledAt); err != nil {
			return err
		}
		_, err := m.db.connection(ctx).ExecContext(ctx, `UPDATE model_attempts SET state=?,finished_at=MAX(started_at,?),open_digest=NULL,
		    endpoint_failure=CASE WHEN endpoint_json IS NOT NULL THEN 'process stopped before endpoint completion was recorded' ELSE '' END
		    WHERE state=?`, modelref.InvocationUnknown, settledAt.UTC().UnixNano(), modelref.InvocationStarted)
		if err != nil {
			return fmt.Errorf("sqlite: recover interrupted model endpoints: %w", err)
		}
		return nil
	})
}

func (m *ModelInvocationStore) EndpointForCaller(ctx context.Context, caller string) (modelref.EndpointObservation, bool, error) {
	return scopedPair(ctx, m.db.read, func(ctx context.Context) (modelref.EndpointObservation, bool, error) {
		row := m.db.connection(ctx).QueryRowContext(ctx, `SELECT `+endpointObservationColumns+` FROM visible_model_attempts WHERE caller_id=?`, caller)
		value, err := scanEndpointObservation(row)
		if errors.Is(err, sql.ErrNoRows) {
			return modelref.EndpointObservation{}, false, nil
		}
		return value, err == nil, err
	})
}

func (m *ModelInvocationStore) RecoverModelInvocation(ctx context.Context, abandoned runs.ModelInvocationRecovery) error {
	sessionID, runID, segmentID, callID := abandoned.SessionID, abandoned.RunID, abandoned.SegmentID, abandoned.CallID
	startedAt, finishedAt, source := abandoned.StartedAt, abandoned.FinishedAt, abandoned.Endpoint
	return m.db.write(ctx, func(ctx context.Context) error {
		var actualPurpose string
		if err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT logical_purpose FROM model_invocations WHERE call_id=?`, callID).Scan(&actualPurpose); err != nil {
			return err
		}
		if actualPurpose != abandoned.Purpose.String() {
			return errors.New("sqlite: recovered model purpose changed")
		}
		if source != nil {
			if err := m.validateRecoveryEndpoint(ctx, callID, *source); err != nil {
				return err
			}
		}
		if source == nil || !source.HasResponse() {
			return m.RecordModelInvocation(ctx, sessionID, runID, runs.ModelInvocationCommit{
				Purpose: abandoned.Purpose, CallID: callID, SegmentID: segmentID,
				State: modelref.InvocationUnknown, StartedAt: startedAt, FinishedAt: finishedAt,
			})
		}
		if err := instant.Validate(startedAt, finishedAt); err != nil {
			return err
		}
		result, err := m.db.connection(ctx).ExecContext(ctx, `UPDATE model_invocations AS logical
	SET state=?,finished_at=?,outcome_evidence=physical.outcome_evidence FROM visible_model_attempts AS physical
	WHERE logical.call_id=? AND logical.session_id=? AND logical.run_id=? AND logical.segment_id=?
	AND logical.state=? AND logical.started_at=?
	AND physical.call_id=? AND physical.session_id=logical.session_id
	AND physical.run_id=logical.run_id AND physical.segment_id=logical.segment_id`,
			string(modelref.InvocationFailed), finishedAt.UTC().UnixNano(), callID, sessionID, runID, segmentID,
			string(modelref.InvocationStarted), startedAt.UTC().UnixNano(), source.Snapshot().Invocation.ID)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return errors.New("sqlite: recovered endpoint or logical call changed before settlement")
		}
		return nil
	})
}

func (m *ModelInvocationStore) VisitEndpointUsage(ctx context.Context, sessionID identity.SessionID, since, until time.Time, yield func(modelref.EndpointUsage) error) error {
	if yield == nil {
		return errors.New("sqlite: endpoint usage consumer is required")
	}
	if err := instant.Validate(since, until); err != nil {
		return err
	}
	return m.db.read(ctx, func(ctx context.Context) error {
		query := `SELECT call_id,caller_id,origin,provider,model,session_id,run_id,endpoint_project_id,
               state,started_at,tokens,endpoint_cost_nano_usd FROM model_attempts WHERE started_at<?`
		args := []any{until.UnixNano()}
		if !sessionID.IsZero() {
			query += ` AND session_id=?`
			args = append(args, sessionID)
		}
		if !since.IsZero() {
			query += ` AND started_at>=?`
			args = append(args, since.UTC().UnixNano())
		}
		query += ` ORDER BY started_at,call_id`
		rows, err := m.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var value modelref.EndpointUsage
			var startedAt int64
			var provider, model string
			var tokens *string
			var cost *int64
			if err := rows.Scan(&value.ID, &value.CallerID, &value.Origin, &provider, &model, &value.SessionID, &value.RunID, &value.ProjectID, &value.State, &startedAt, &tokens, &cost); err != nil {
				return err
			}
			value.StartedAt = time.Unix(0, startedAt).UTC()
			if value.Model, err = flamemodel.New(provider, model); err != nil {
				return err
			}
			if tokens != nil {
				value.Tokens = new(accounting.Tokens)
				if err := decodeStoredJSON([]byte(*tokens), value.Tokens); err != nil {
					return err
				}
				if err := value.Tokens.Validate(); err != nil {
					return err
				}
			}
			value.Cost, err = accounting.CostFromOptionalNanoUSD(cost)
			if err != nil {
				return err
			}
			if err := yield(value); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}

func (m *ModelInvocationStore) ListIndependentEndpoints(ctx context.Context) ([]modelref.EndpointObservation, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) ([]modelref.EndpointObservation, error) {
		return m.collectEndpointObservations(ctx, `SELECT `+endpointObservationColumns+` FROM visible_model_attempts AS physical
 WHERE run_id IN (SELECT run_id FROM runs WHERE state!=?)
 AND NOT EXISTS(SELECT 1 FROM model_invocations logical WHERE logical.call_id=physical.caller_id)
 ORDER BY session_id,run_id,call_id`, string(rundomain.Finished))
	})
}

func (m *ModelInvocationStore) validateRecoveryEndpoint(ctx context.Context, callerID string, expected modelref.EndpointObservation) error {
	record := expected.Snapshot()
	source, found, err := m.EndpointForCaller(ctx, callerID)
	if err != nil {
		return err
	}
	if !found || record.RunID.IsZero() || source.Snapshot() != record {
		return errors.New("sqlite: model endpoint recovery source changed")
	}
	return nil
}

func (m *ModelInvocationStore) ValidateIndependentEndpoint(ctx context.Context, expected modelref.EndpointObservation) error {
	return m.db.read(ctx, func(ctx context.Context) error {
		if err := m.validateRecoveryEndpoint(ctx, expected.CallerID(), expected); err != nil {
			return err
		}
		var logical int
		if err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT count(*) FROM model_invocations WHERE call_id=?`, expected.CallerID()).Scan(&logical); err != nil {
			return err
		}
		if logical != 0 {
			return errors.New("sqlite: independent endpoint has a logical accounting owner")
		}
		return nil
	})
}

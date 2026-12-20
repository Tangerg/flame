package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"go.opentelemetry.io/otel/trace"
)

type storedOutcome struct {
	Value   jsontext.Value        `json:"value,omitzero"`
	Problem *protocol.FailureData `json:"problem,omitzero"`
}

func encodeAcknowledgement(err error) ([]byte, error) {
	if err != nil {
		return encodeStoredOutcome(failed(projectError(err)))
	}
	return encodeStoredOutcome(protocol.OperationResult{Value: struct{}{}})
}

type keyedCall struct {
	replay      *operation.Replay
	method      *Method
	key         string
	fingerprint string
	admit       operation.ReplayAdmission
}

type ownedReplay func(target *Handler, ctx context.Context, parameters any, call keyedCall) protocol.OperationResult

var errIdempotencyRebound = errors.New("idempotency key is already bound to another operation")

func (e *Endpoint) replayOperation(ctx context.Context, method *Method, parameters admittedParameters, key string) protocol.OperationResult {
	// The original receipt can be read while the capability used to produce it
	// is unavailable. Check today's requirements only for a new admission.
	admit := func(ctx context.Context) error {
		if failure := e.enforceCapabilities(method.Meta, parameters.members); failure != nil {
			return failure
		}
		return nil
	}
	fingerprint, err := operationFingerprint(method.Meta.Name, parameters.value)
	if err != nil {
		return failed(projectError(fmt.Errorf("idempotency: fingerprint operation: %w", err)))
	}
	call := keyedCall{replay: e.idempotency, method: method, key: key, fingerprint: fingerprint, admit: admit}
	return method.ownedReplay(e.target, ctx, parameters.value, call)
}

func (c keyedCall) result(ctx context.Context, payload []byte, err error) protocol.OperationResult {
	switch {
	case err == nil:
		return replayOutcome(c.method, payload)
	case errors.Is(err, frame.ErrConflict):
		return failed(protocol.NewFailure(protocol.ErrKeyConflict, errIdempotencyRebound.Error()))
	case errors.Is(err, operation.ErrOutcomePending):
		c.reportUnconfirmed(ctx, err)
		return failed(protocol.NewFailure(protocol.ErrCommandProcessing, operation.ErrOutcomePending.Error()))
	case errors.Is(err, operation.ErrInProgress):
		return failed(protocol.NewFailure(protocol.ErrCommandProcessing, operation.ErrInProgress.Error()))
	default:
		return failed(projectError(err))
	}
}

func (c keyedCall) reportUnconfirmed(ctx context.Context, err error) {
	slog.ErrorContext(ctx, "delivery: idempotency receipt is unconfirmed after a completed operation", telemetry.RPCMethod(c.method.Meta.Name.String()), telemetry.Error(err))
	trace.SpanFromContext(ctx).RecordError(fmt.Errorf("idempotency: store %s replay: %w", c.method.Meta.Name, err))
}

func (c keyedCall) invokeAtomic(ctx context.Context, commit func(atomicOutcome) error) protocol.OperationResult {
	payload, err := c.replay.InvokeAtomic(ctx, c.key, c.fingerprint, c.admit, func(complete *operation.AtomicCompletion) error {
		err := commit(atomicOutcome{method: c.method, complete: complete})
		if err == nil || complete.Attempted() {
			return err
		}
		// An admission failure leaves the key unused. A business refusal made
		// before the write is a decision and must survive subsequent changes.
		failure := projectError(err)
		if protocol.ProblemScope(failure.Problem().Code) == protocol.ProblemCommon {
			return err
		}
		return complete.Commit(ctx, func(context.Context) ([]byte, error) {
			return encodeStoredOutcome(failed(failure))
		})
	})
	return c.result(ctx, payload, err)
}

func atomicReplay[Params any](commit func(*Handler, context.Context, Params, atomicOutcome) error) func(*Handler, context.Context, Params, keyedCall) protocol.OperationResult {
	return func(owner *Handler, ctx context.Context, in Params, call keyedCall) protocol.OperationResult {
		return call.invokeAtomic(ctx, func(outcome atomicOutcome) error {
			return commit(owner, ctx, in, outcome)
		})
	}
}

type atomicOutcome struct {
	method   *Method
	complete *operation.AtomicCompletion
}

func (o atomicOutcome) acknowledgement() operation.Reply[struct{}] {
	return atomicReply(o.complete, func(struct{}) ([]byte, error) { return encodeAtomicResult(o.method, struct{}{}) })
}

func (o atomicOutcome) sessionView() operation.Reply[sessions.CatalogEntry] {
	return atomicReply(o.complete, func(result sessions.CatalogEntry) ([]byte, error) {
		view := presentSession(result)
		return encodeAtomicResult(o.method, &view)
	})
}

func (o atomicOutcome) project() operation.Reply[project.Project] {
	return atomicReply(o.complete, func(result project.Project) ([]byte, error) {
		return encodeAtomicResult(o.method, presentProject(result))
	})
}

func atomicReply[T any](complete *operation.AtomicCompletion, encode func(T) ([]byte, error)) operation.Reply[T] {
	return atomicWriteReply(complete, func(_ context.Context, value T) ([]byte, error) { return encode(value) })
}
func atomicWriteReply[T any](complete *operation.AtomicCompletion, encode func(context.Context, T) ([]byte, error)) operation.Reply[T] {
	return func(ctx context.Context, write func(context.Context) (T, error)) error {
		return complete.Commit(ctx, func(tx context.Context) ([]byte, error) {
			value, err := write(tx)
			if err != nil {
				return nil, err
			}
			return encode(tx, value)
		})
	}
}

func encodeAtomicResult(method *Method, value any) ([]byte, error) {
	if err := method.Meta.ValidateResult(value); err != nil {
		return nil, err
	}
	return encodeStoredOutcome(protocol.OperationResult{Value: value})
}

func replayOutcome(method *Method, payload []byte) protocol.OperationResult {
	var stored storedOutcome
	if err := decodeStoredJSON(payload, &stored); err != nil {
		return failed(projectError(fmt.Errorf("idempotency: decode stored outcome: %w", err)))
	}
	if (len(stored.Value) == 0) == (stored.Problem == nil) {
		return failed(projectError(errors.New("idempotency: stored outcome must contain exactly one value or problem")))
	}
	if stored.Problem != nil {
		failure, err := protocol.DecodeRecordedFailure(*stored.Problem)
		if err != nil {
			return failed(projectError(fmt.Errorf("idempotency: decode stored problem: %w", err)))
		}
		return failed(failure)
	}
	value, err := method.Meta.DecodeResult(stored.Value)
	if err != nil {
		return failed(projectError(fmt.Errorf("idempotency: decode stored result: %w", err)))
	}
	if rollback, ok := value.(*protocol.RollbackResult); ok {
		expireDraft(rollback)
	}
	return protocol.OperationResult{Value: value}
}

func encodeStoredOutcome(result protocol.OperationResult) ([]byte, error) {
	var stored storedOutcome
	if result.Failure != nil {
		problem := result.Failure.Problem()
		stored.Problem = &problem
	} else {
		encoded, err := json.Marshal(result.Value, json.Deterministic(true))
		if err != nil {
			return nil, err
		}
		stored.Value = encoded
	}
	return json.Marshal(stored, json.Deterministic(true))
}

func decodeStoredJSON(encoded []byte, target any) error {
	return json.Unmarshal(encoded, target, json.RejectUnknownMembers(true))
}

func operationFingerprint(name Name, parameters any) (string, error) {
	// Two requests carrying the same parameters must hash alike, and
	// encoding/json/v2 leaves map members in iteration order.
	encoded, err := json.Marshal(parameters, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, _ = hash.Write([]byte(name))
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write(encoded)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func registerExternalCommand[P, T any](registry *Registry, meta MethodMeta, apply func(*Handler, context.Context, P) (*T, error)) {
	meta.Result = reflect.TypeFor[*T]()

	loss := protocol.ErrOutcomeUnknown
	if slices.Contains(meta.Errors, protocol.ErrEffectUnresolved) {
		loss = protocol.ErrEffectUnresolved
	}
	method := registry.command(meta, func(owner *Handler, ctx context.Context, in P, call keyedCall) protocol.OperationResult {
		payload, err := call.replay.InvokeOnce(ctx, call.key, call.fingerprint, call.admit, func() ([]byte, error) {
			value, err := apply(owner, ctx, in)
			if err != nil {
				if projectError(err).Problem().Recovery == protocol.RecoverLookup {
					return nil, err
				}
				return encodeAcknowledgement(err)
			}
			return encodeAtomicResult(call.method, value)
		})
		if errors.Is(err, operation.ErrOutcomePending) {
			if err != operation.ErrOutcomePending {
				call.reportUnconfirmed(ctx, err)
			}
			return failed(projectError(loss))
		}
		return call.result(ctx, payload, err)
	})
	method.dispatchLoss = loss
}

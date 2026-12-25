package delivery

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"time"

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
	content     operation.ContentStore
	method      *Method
	key         string
	fingerprint string
	admit       operation.ReplayAdmission
	dispatch    operation.Dispatch
}

func (c keyedCall) workflow() operation.WorkflowSubmission {
	return operation.WorkflowSubmission{
		Receipt:  operation.ReplayClaim{Key: c.key, Fingerprint: c.fingerprint},
		Dispatch: c.dispatch,
	}
}

type ownedReplay func(target *Handler, ctx context.Context, parameters any, call keyedCall) protocol.OperationResult

var errIdempotencyRebound = errors.New("idempotency key is already bound to another operation")

func (e *Endpoint) replayOperation(ctx context.Context, method *Method, parameters admittedParameters, key string, wait time.Duration) protocol.OperationResult {
	// The original receipt can be read while the capability used to produce it
	// is unavailable. Check today's requirements only for a new admission.
	admit := func(ctx context.Context) error {
		if failure := e.enforceCapabilities(method.Meta, parameters.members); failure != nil {
			return failure
		}
		return nil
	}
	call := keyedCall{replay: e.idempotency, content: e.store, method: method, key: key, fingerprint: parameters.fingerprint, admit: admit}
	if method.external {
		return e.observeExternal(ctx, call, parameters.value, wait)
	}
	return method.ownedReplay(e.target, ctx, parameters.value, call)
}

func (c keyedCall) result(ctx context.Context, payload []byte, err error) protocol.OperationResult {
	switch {
	case err == nil:
		return replayOutcome(ctx, c.content, c.method, payload)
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

// ended tells how a command failed that nothing but its own error describes.
// Without a decision it may have taken effect.
func (c keyedCall) ended(ctx context.Context, err error) protocol.Failure {
	failure := projectError(err)
	if !failure.Problem().Undecided() {
		return failure
	}
	slog.ErrorContext(ctx, "delivery: command ended without a decision", telemetry.RPCMethod(c.method.Meta.Name.String()), telemetry.Error(err))
	return protocol.NewFailure(protocol.ErrOutcomeUnknown, failure.Problem().Message, err)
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

// The same typed result identifies the public references for direct delivery,
// replay and lookup. Availability governs the body, never the original identity.
func resultReferences(value any) []protocol.Ref {
	switch v := value.(type) {
	case *protocol.RollbackResult:
		return []protocol.Ref{{Type: "Maintenance", ID: v.Maintenance.ID}}
	case *protocol.Exported:
		return []protocol.Ref{{Type: "Content", ID: v.File.Ref}}
	case *protocol.Forked:
		return []protocol.Ref{{Type: "Session", ID: v.Session.ID}, {Type: "Content", ID: v.Remap.Ref}}
	case *protocol.Content:
		return []protocol.Ref{{Type: "Content", ID: v.Ref}}
	case *protocol.MCPAuthorization:
		return []protocol.Ref{{Type: "Authorization", ID: v.ID}}
	}
	if ref, ok := realmReference(value); ok {
		return []protocol.Ref{ref}
	}
	return nil
}

func (stored *storedOutcome) result(ctx context.Context, store operation.ContentStore, meta MethodMeta, include bool) (any, error) {
	if meta.Name != sessionsRollback {
		return meta.DecodeResult(stored.Value)
	}
	// Private draft blocks are never part of the command record. A status
	// lookup only needs the maintenance identity and cannot request them.
	var rollback protocol.RollbackResult
	if err := decodeStoredJSON(stored.Value, &rollback); err != nil {
		return nil, err
	}
	if include {
		if err := discloseDraft(ctx, store, &rollback); err != nil {
			return nil, err
		}
		if err := meta.ValidateResult(&rollback); err != nil {
			return nil, err
		}
		data, err := json.Marshal(rollback)
		if err != nil {
			return nil, err
		}
		stored.Value = data
	}
	return &rollback, nil
}

func checkReceiptContent(ctx context.Context, store operation.ContentStore, refs []protocol.Ref) error {
	for _, ref := range refs {
		if ref.Type != "Content" {
			continue
		}
		available, err := store.ContentAvailable(ctx, ref.ID, time.Now())
		if err != nil {
			return err
		}
		if !available {
			return protocol.ErrContentGone
		}
	}
	return nil
}

func replayOutcome(ctx context.Context, store operation.ContentStore, method *Method, payload []byte) protocol.OperationResult {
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
	value, err := stored.result(ctx, store, method.Meta, true)
	if err != nil {
		return failed(projectError(fmt.Errorf("idempotency: decode stored result: %w", err)))
	}
	if err := checkReceiptContent(ctx, store, resultReferences(value)); err != nil {
		return failed(protocol.WithRegistration(projectError(err), true))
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

func (e *Endpoint) operationFingerprint(name Name, canonical []byte) string {
	// Use the store's persistent key so even a low-entropy secret is not
	// recorded as a public digest of a predictable parameter document.
	hash := hmac.New(sha256.New, e.target.views.actionKey[:])
	_, _ = hash.Write([]byte("intent\x00" + string(name) + "\x00"))
	_, _ = hash.Write(canonical)
	return hex.EncodeToString(hash.Sum(nil))
}

func registerExternalCommand[P, T any](registry *Registry, meta MethodMeta, apply func(*Handler, context.Context, P) (*T, error)) {
	meta.Result = reflect.TypeFor[*T]()

	registry.external(meta, func(owner *Handler, ctx context.Context, in P, call keyedCall) protocol.OperationResult {
		payload, err := call.replay.InvokeOnce(ctx, call.key, call.fingerprint, call.admit, call.dispatch, func(work context.Context) ([]byte, error) {
			value, err := apply(owner, work, in)
			var payload []byte
			if err == nil {
				payload, err = encodeAtomicResult(call.method, value)
			}
			if err != nil {
				payload, err = encodeAcknowledgement(call.ended(work, err))
			}
			return payload, err
		})
		if errors.Is(err, operation.ErrOutcomePending) {
			if err != operation.ErrOutcomePending {
				call.reportUnconfirmed(ctx, err)
			}
			return failed(projectError(protocol.ErrDispatchUnconfirmed))
		}
		return call.result(ctx, payload, err)
	})
}

package delivery

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

type Endpoint struct {
	target               any
	store                operation.ReplayStore
	idempotency          *operation.Replay
	idempotencyNamespace operation.ReplayNamespace
	invocations          *invocationGroup
	validateStorage      func() error
}

type EndpointConfig struct {
	ValidateStorage  func() error
	IdempotencyStore operation.ReplayStore
	Lifetime         context.Context
}

func NewEndpoint(target any, config EndpointConfig) (*Endpoint, error) {
	if lo.IsNil(config.Lifetime) || config.ValidateStorage == nil {
		return nil, errors.New("delivery endpoint: lifetime and storage ownership check are required")
	}
	replay, err := operation.NewReplay(config.IdempotencyStore)
	if err != nil {
		return nil, fmt.Errorf("delivery endpoint: %w", err)
	}
	return &Endpoint{
		validateStorage:      config.ValidateStorage,
		target:               target,
		store:                config.IdempotencyStore,
		idempotency:          replay,
		idempotencyNamespace: config.IdempotencyStore.Namespace(),
		invocations:          newInvocationGroup(config.Lifetime),
	}, nil
}

type admittedParameters struct {
	value   any
	members protocol.WireMembers
}

func (e *Endpoint) Invoke(ctx context.Context, name Name, parameters any, options protocol.CallMetadata) protocol.OperationResult {
	return e.invoke(ctx, name, options, func(method MethodMeta) (admittedParameters, protocol.Failure) {
		if err := protocol.ValidateWireTree(options.RequestMeta); err != nil {
			return admittedParameters{}, protocol.InvalidParameters(err)
		}
		if reflect.TypeOf(parameters) != method.Params {
			return admittedParameters{}, protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("%s parameters have type %T, want %s", name, parameters, method.Params))
		}
		members, err := protocol.InspectWire(parameters)
		if err != nil {
			return admittedParameters{}, protocol.InvalidParameters(err)
		}
		return admittedParameters{value: parameters, members: members}, nil
	})
}

// The envelope admits request metadata before the endpoint handles method parameters.
func (e *Endpoint) InvokeWire(ctx context.Context, name Name, encoded []byte, options protocol.CallMetadata) protocol.OperationResult {
	if len(encoded) == 0 {
		encoded = []byte(`{}`)
	}
	return e.invoke(ctx, name, options, func(method MethodMeta) (admittedParameters, protocol.Failure) {
		target := reflect.New(method.Params)
		members, err := protocol.DecodeRequest(encoded, target.Interface())
		if err != nil {
			return admittedParameters{}, protocol.ProjectError(err)
		}
		return admittedParameters{value: target.Elem().Interface(), members: members}, nil
	})
}

func (e *Endpoint) admit(ctx context.Context) (context.Context, func(), error) {
	ctx, release, err := e.invocations.attach(ctx)
	if err != nil {
		return nil, nil, err
	}
	if err := e.validateStorage(); err != nil {
		release()
		return nil, nil, err
	}
	return ctx, release, nil
}

func (e *Endpoint) StoreNamespace() string {
	return e.idempotencyNamespace.String()
}

func (e *Endpoint) invoke(ctx context.Context, name Name, options protocol.CallMetadata, admit func(MethodMeta) (admittedParameters, protocol.Failure)) protocol.OperationResult {
	ctx, release, err := e.admit(ctx)
	if err != nil {
		return failed(projectError(err))
	}
	defer func() {
		if release != nil {
			release()
		}
	}()
	method, found := contract.lookup(name)
	if !found {
		return failed(protocol.NewFailure(protocol.ErrMethodNotFound, fmt.Sprintf("unknown method %q", name)))
	}
	if failure := validateCallerIdentity(options); failure != nil {
		return failed(failure)
	}
	if options.IdempotencyKey != "" && options.IdempotencyNamespace != "" &&
		options.IdempotencyNamespace != e.idempotencyNamespace.String() {
		return failed(protocol.NewFailure(protocol.ErrIdempotencyStoreMismatch, "idempotency namespace does not identify this Runtime store"))
	}
	parameters, failure := admit(method.Meta)
	if failure != nil {
		return failed(failure)
	}
	if err := frame.ContextError(ctx); err != nil {
		return failed(projectError(err))
	}
	if method.prepare != nil {
		prepared, err := method.prepare(e.target, ctx, parameters.value)
		if err != nil {
			return failed(projectError(err))
		}
		method = prepared
	}
	if failure := validateMethodOptions(method.Meta, options); failure != nil {
		return failed(failure)
	}
	publicKey := options.IdempotencyKey
	ctx, options, err = e.bind(ctx, method, parameters.value, options)
	if err != nil {
		return failed(projectError(err))
	}
	result := e.dispatch(ctx, method, parameters, options.IdempotencyKey)
	if options.IdempotencyKey != "" {
		e.store.CommandsChanged()
	}
	if result.Failure == nil && publicKey != "" && method.Meta.ReturnsDecision() {
		record, err := e.idempotency.CommittedEvidence(ctx, options.IdempotencyKey)
		if err != nil {
			return failed(projectError(err))
		}
		result.Receipt = commandReceipt(e.StoreNamespace(), publicKey, record)
		if result.Receipt.Method != name.String() || result.Receipt.RequestID == "" {
			return failed(projectError(operation.ErrOutcomeConflict))
		}
	}
	if result.Events == nil {
		return result
	}
	result.Events = ownStream(ctx, result.Events, release)
	release = nil
	return result
}

// A key created only in the response cannot survive a lost acknowledgement.
func (e *Endpoint) bind(ctx context.Context, method *Method, parameters any, options protocol.CallMetadata) (context.Context, protocol.CallMetadata, error) {
	options.IdempotencyKey = operation.ScopedKey(ctx, options.IdempotencyKey)
	ctx = operation.Bind(ctx, e.idempotencyNamespace.String(), options.IdempotencyKey)
	ctx = operation.Originate(ctx, method.Meta.Name.String())
	if method.Meta.Idempotency == idempotencyOwnerPlugin {
		ctx = operation.BindPlugin(ctx, options.IdempotencyKey, operation.Identity(ctx))
	}
	ctx = WithRequestMeta(ctx, options.RequestMeta)
	if method.Meta.Idempotency != IdempotencyOwnerRun {
		return ctx, options, nil
	}
	fingerprint, err := runCommandFingerprint(method.Meta.Name, parameters, options.RequestMeta.ClientCapabilities)
	if err != nil {
		return nil, options, fmt.Errorf("idempotency: fingerprint operation: %w", err)
	}
	return withCommandIdentity(ctx, commandIdentity{key: options.IdempotencyKey, fingerprint: fingerprint}), options, nil
}

func (e *Endpoint) dispatch(ctx context.Context, method *Method, parameters admittedParameters, key string) protocol.OperationResult {
	policy := method.Meta.Idempotency
	if policy.ReplaysResponse() {
		return e.replayOperation(ctx, method, parameters, key)
	}
	if failure := e.enforceCapabilities(ctx, method.Meta, parameters.members); failure != nil {
		return failed(failure)
	}
	if policy == IdempotencyOwnerRun {
		releaseKey, err := e.idempotency.Serialize(ctx, key)
		if err != nil {
			return failed(projectError(err))
		}
		defer releaseKey()
	}
	return e.execute(ctx, method, parameters.value)
}

func (e *Endpoint) execute(ctx context.Context, method *Method, parameters any) protocol.OperationResult {
	raw := method.invoke(e.target, ctx, parameters)
	if raw.err != nil {
		return failed(projectError(raw.err))
	}
	if err := method.Meta.ValidateResult(raw.value); err != nil {
		return failed(runtimeProduced("an invalid response", err))
	}
	if method.Meta.Kind == KindStream && raw.events == nil {
		return failed(runtimeProduced("a missing event stream", fmt.Errorf("%s requires an observation", method.Meta.Name)))
	}
	return protocol.OperationResult{Value: raw.value, Events: validateEvents(ctx, method.Meta.Event, raw.events)}
}

func validateEvents(ctx context.Context, eventType reflect.Type, events iter.Seq2[any, error]) iter.Seq2[any, error] {
	if events == nil {
		return nil
	}
	return func(yield func(any, error) bool) {
		for event, err := range events {
			if err != nil {
				if ctx.Err() == nil {
					err = projectError(err)
				}
				yield(nil, err)
				return
			}
			if actual := reflect.TypeOf(event); actual != eventType {
				yield(nil, runtimeProduced(
					"an event with an invalid type",
					fmt.Errorf("event has type %s, want %s", actual, eventType),
				))
				return
			}
			if err := protocol.ValidateWireTree(event); err != nil {
				yield(nil, runtimeProduced("an invalid event", err))
				return
			}
			if !yield(event, nil) {
				return
			}
		}
	}
}

func validateCallerIdentity(options protocol.CallMetadata) protocol.Failure {
	key := options.IdempotencyKey
	if key != "" {
		if err := protocol.ValidateIdempotencyKey(key); err != nil {
			return protocol.InvalidParameters(err)
		}
		if runs.ReservedCommandKey(key) {
			return protocol.NewFailure(protocol.ErrInvalidParams, "idempotency key belongs to a Runtime workflow")
		}
	}
	switch {
	case options.IdempotencyNamespace == "":
		return nil
	case key == "":
		return protocol.NewFailure(protocol.ErrInvalidParams, "an idempotency namespace requires an idempotency key")
	}
	if _, err := operation.ParseReplayNamespace(options.IdempotencyNamespace); err != nil {
		return protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("idempotency namespace: %v", err))
	}
	return nil
}

func validateMethodOptions(method MethodMeta, options protocol.CallMetadata) protocol.Failure {
	switch {
	case options.IdempotencyKey != "" && !method.Idempotency.Replays():
		return protocol.NewFailure(protocol.ErrInvalidParams, "this operation does not accept an idempotency key")
	case options.IdempotencyKey == "" && method.RequiresCommand():
		return protocol.NewFailure(protocol.ErrInvalidParams, "this command requires an idempotency key retained by its caller")
	}
	return nil
}

func failed(failure protocol.Failure) protocol.OperationResult {
	return protocol.OperationResult{Failure: failure}
}

type commandIdentity struct {
	key         string
	fingerprint string
}

type commandIdentityKey struct{}

func withCommandIdentity(ctx context.Context, identity commandIdentity) context.Context {
	return context.WithValue(ctx, commandIdentityKey{}, identity)
}

func commandIdentityFrom(ctx context.Context) (commandIdentity, bool) {
	identity, ok := ctx.Value(commandIdentityKey{}).(commandIdentity)
	return identity, ok
}

func (e *Endpoint) Call[Params, Response any](
	ctx context.Context,
	name Name,
	parameters Params,
	options protocol.CallMetadata,
) (Response, error) {
	var zero Response
	result := e.Invoke(ctx, name, parameters, options)
	if result.Failure != nil {
		return zero, result.Failure
	}
	value, ok := result.ValueAs[Response]()
	if !ok {
		return zero, runtimeProduced(
			"a response with an invalid type",
			fmt.Errorf("response has type %T, want %T", result.Value, zero),
		)
	}
	return value, nil
}

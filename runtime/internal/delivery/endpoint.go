package delivery

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

type Endpoint struct {
	target          *Handler
	store           operation.ReplayStore
	idempotency     *operation.Replay
	invocations     *invocationGroup
	streams         chan struct{}
	validateStorage func() error
}

type EndpointConfig struct {
	ValidateStorage  func() error
	IdempotencyStore operation.ReplayStore
	Lifetime         context.Context
}

func NewEndpoint(target *Handler, config EndpointConfig) (*Endpoint, error) {
	if target == nil || lo.IsNil(config.Lifetime) || config.ValidateStorage == nil {
		return nil, errors.New("delivery endpoint: handler, lifetime and storage ownership check are required")
	}
	replay, err := operation.NewReplay(config.IdempotencyStore)
	if err != nil {
		return nil, fmt.Errorf("delivery endpoint: %w", err)
	}
	return &Endpoint{
		validateStorage: config.ValidateStorage,
		target:          target,
		store:           config.IdempotencyStore,
		idempotency:     replay,
		invocations:     newInvocationGroup(config.Lifetime),
		streams:         make(chan struct{}, MaxStreams),
	}, nil
}

type admittedParameters struct {
	value   any
	members protocol.WireMembers
}

func (e *Endpoint) Invoke(ctx context.Context, name Name, parameters any, options protocol.CommandOptions) protocol.OperationResult {
	return e.invoke(ctx, name, options, func(method MethodMeta) (admittedParameters, protocol.Failure) {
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
func (e *Endpoint) InvokeWire(ctx context.Context, name Name, encoded []byte, options protocol.CommandOptions) protocol.OperationResult {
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

func (e *Endpoint) Scope(ctx context.Context) string {
	return e.store.StoreIdentity().Scope(ctx)
}

func (e *Endpoint) invoke(ctx context.Context, name Name, options protocol.CommandOptions, admit func(MethodMeta) (admittedParameters, protocol.Failure)) protocol.OperationResult {
	decline := func(failure protocol.Failure) protocol.OperationResult {
		if options.IdempotencyKey != "" {
			failure = protocol.WithRegistration(failure, false)
		}
		return failed(failure)
	}
	ctx, release, err := e.admit(ctx)
	if err != nil {
		return decline(projectError(err))
	}
	defer func() {
		if release != nil {
			release()
		}
	}()
	method, found := contract.lookup(name)
	if !found {
		return decline(protocol.NewFailure(protocol.ErrMethodNotFound, fmt.Sprintf("unknown method %q", name)))
	}
	if failure := validateCallerIdentity(options); failure != nil {
		return decline(failure)
	}
	parameters, failure := admit(method.Meta)
	if failure != nil {
		return decline(failure)
	}
	if err := frame.ContextError(ctx); err != nil {
		return decline(projectError(err))
	}
	ctx, err = e.authorizeBrowser(ctx, name, parameters.value)
	if err != nil {
		return decline(projectError(err))
	}
	if options.IdempotencyNamespace != "" && options.IdempotencyNamespace != e.Scope(ctx) {
		return decline(protocol.NewFailure(protocol.ErrScopeMismatch, "command scope does not identify this store and caller"))
	}
	if method.prepare == nil {
		if failure := validateMethodOptions(method.Meta, options); failure != nil {
			return decline(failure)
		}
	}
	if err := method.Meta.checkAudience(ctx); err != nil {
		return decline(projectError(err))
	}
	if method.prepare != nil {
		if key := options.IdempotencyKey; key != "" {
			record, found, err := e.store.InspectCommand(ctx, operation.ScopedKey(ctx, key))
			if err != nil {
				return decline(projectError(err))
			}
			if found && record.Retired() {
				return failed(protocol.WithRegistration(projectError(protocol.ErrCommandRetired), true))
			}
		}

		prepared, err := method.prepare(e.target, ctx, parameters.value)
		if err != nil {
			return decline(projectError(err))
		}
		method = prepared
		if failure := validateMethodOptions(method.Meta, options); failure != nil {
			return decline(failure)
		}
	}
	if method.Meta.Kind == KindStream {
		select {
		case e.streams <- struct{}{}:
			finish := release
			release = func() { <-e.streams; finish() }
		default:
			return decline(protocol.NewFailure(protocol.ErrRateLimited, "concurrent stream limit reached"))
		}
	}
	publicKey := options.IdempotencyKey
	ctx, options, err = e.bind(ctx, method, parameters.value, options)
	if err != nil {
		return decline(projectError(err))
	}
	wait := options.WaitBudget()
	if key := options.IdempotencyKey; key != "" {
		releaseKey, err := e.idempotency.Serialize(ctx, key, wait)
		if errors.Is(err, operation.ErrInProgress) {
			return failed(protocol.NewFailure(protocol.ErrCommandProcessing, err.Error()))
		}
		if err != nil {
			return failed(projectError(err))
		}
		defer releaseKey()
	}
	result := e.dispatch(ctx, method, parameters, options.IdempotencyKey, publicKey, wait)
	if options.IdempotencyKey != "" {
		e.store.CommandsChanged()
	}
	accepted := result.Failure == nil ||
		method.dispatchLoss != nil && errors.Is(result.Failure, method.dispatchLoss) ||
		name == PluginsCall && (errors.Is(result.Failure, protocol.ErrPluginRefused) || errors.Is(result.Failure, plugin.ErrCommandUnconfirmed) || errors.Is(result.Failure, protocol.ErrCommandProcessing))
	if accepted && publicKey != "" && method.Meta.ReturnsDecision() {
		record, err := e.idempotency.CommittedEvidence(ctx, options.IdempotencyKey)
		if err != nil {
			return failed(projectError(err))
		}
		result.Receipt = commandReceipt(e.Scope(ctx), publicKey, record)
		if ref, ok := realmReference(result.Value); ok {
			result.Receipt.Refs = []protocol.Ref{ref}
		}
		if result.Receipt.Method != name.String() || result.Receipt.RequestID == "" {
			return failed(projectError(operation.ErrOutcomeConflict))
		}
	}
	if failure := result.Failure; failure != nil && publicKey != "" && !accepted && !failure.Recorded() {
		// A failed attempt can still have an outstanding owner. An absent
		// record only establishes non-admission for a definite refusal.
		if failure.Problem().Recovery != protocol.RecoverLookup {
			record, found, readErr := e.store.InspectCommand(ctx, options.IdempotencyKey)
			switch {
			case readErr == nil && !found:
				result.Failure = protocol.WithRegistration(failure, false)
			case readErr == nil && record.Retired() && errors.Is(failure, protocol.ErrKeyConflict):
				result.Failure = protocol.WithRegistration(projectError(protocol.ErrCommandRetired), true)
			}
		}
	}
	if result.Events == nil {
		return result
	}
	result.Events = ownStream(ctx, method.Meta.Operation, result.Events, release)
	release = nil
	return result
}

// A key created only in the response cannot survive a lost acknowledgement.
func (e *Endpoint) bind(ctx context.Context, method *Method, parameters any, options protocol.CommandOptions) (context.Context, protocol.CommandOptions, error) {
	options.IdempotencyKey = operation.ScopedKey(ctx, options.IdempotencyKey)
	ctx = operation.Bind(ctx, e.Scope(ctx), options.IdempotencyKey)
	ctx = operation.Originate(ctx, method.Meta.Name.String())
	if method.Meta.Idempotency == idempotencyOwnerPlugin {
		ctx = operation.BindPlugin(ctx, options.IdempotencyKey, operation.Identity(ctx))
	}
	if method.Meta.Idempotency != IdempotencyOwnerRun {
		return ctx, options, nil
	}
	fingerprint, err := runCommandFingerprint(method.Meta.Name, parameters)
	if err != nil {
		return nil, options, fmt.Errorf("idempotency: fingerprint operation: %w", err)
	}
	return withCommandIdentity(ctx, commandIdentity{key: options.IdempotencyKey, fingerprint: fingerprint}), options, nil
}

func (e *Endpoint) dispatch(ctx context.Context, method *Method, parameters admittedParameters, key, publicKey string, wait time.Duration) protocol.OperationResult {
	policy := method.Meta.Idempotency
	if policy.ReplaysResponse() {
		return e.replayOperation(ctx, method, parameters, key)
	}
	if failure := e.enforceCapabilities(method.Meta, parameters.members); failure != nil {
		return failed(failure)
	}
	var raw rawResult
	if method.plugin != nil {
		raw = e.executePlugin(ctx, method, parameters.value.(protocol.CallPluginRequest), publicKey, wait)
	} else {
		raw = method.invoke(e.target, ctx, parameters.value)
	}
	if raw.err != nil {
		return failed(projectError(raw.err))
	}
	if err := method.Meta.ValidateResult(raw.value); err != nil {
		return failed(runtimeProduced("an invalid response", err))
	}
	if method.Meta.Kind == KindStream && raw.events == nil {
		return failed(runtimeProduced("a missing event stream", fmt.Errorf("%s requires an observation", method.Meta.Name)))
	}
	return protocol.OperationResult{Value: raw.value, Events: validateEvents(ctx, method.Meta, raw.events)}
}

func validateEvents(ctx context.Context, method MethodMeta, events iter.Seq2[any, error]) iter.Seq2[any, error] {
	if events == nil {
		return nil
	}
	return func(yield func(any, error) bool) {
		fail := func(failure protocol.Failure) {
			yield(nil, protocol.NewStreamError(failure, operation.RequestID(ctx), method.Operation == OperationSubscription))
		}
		for event, err := range events {
			if cause := streamCancellation(ctx, method.Operation); cause != nil {
				yield(nil, cause)
				return
			}
			if err != nil {
				fail(projectError(err))
				return
			}
			if actual := reflect.TypeOf(event); actual != method.Event {
				fail(runtimeProduced(
					"an event with an invalid type",
					fmt.Errorf("event has type %s, want %s", actual, method.Event),
				))
				return
			}
			if err := protocol.ValidateWireTree(event); err != nil {
				fail(runtimeProduced("an invalid event", err))
				return
			}
			if !yield(event, nil) {
				return
			}
		}
		if cause := streamCancellation(ctx, method.Operation); cause != nil {
			yield(nil, cause)
		}
	}
}

func validateCallerIdentity(options protocol.CommandOptions) protocol.Failure {
	if _, failure := options.Command(); failure != nil {
		return failure
	}
	if runs.ReservedCommandKey(options.IdempotencyKey) {
		return protocol.NewFailure(protocol.ErrInvalidParams, "idempotency key belongs to a Runtime workflow")
	}
	if options.IdempotencyNamespace == "" {
		return nil
	}
	if err := operation.ValidateReplayNamespace(options.IdempotencyNamespace); err != nil {
		return protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("idempotency namespace: %v", err))
	}
	return nil
}

func validateMethodOptions(method MethodMeta, options protocol.CommandOptions) protocol.Failure {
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
	options protocol.CommandOptions,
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

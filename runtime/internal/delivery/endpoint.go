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
	value       any
	members     protocol.WireMembers
	fingerprint string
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
		if e.Draining() {
			return nil, nil, protocol.NewFailure(protocol.ErrUnavailable, errRuntimeStopping.Error(), err)
		}
		return nil, nil, err
	}
	if err := e.validateStorage(); err != nil {
		release()
		return nil, nil, protocol.NewFailure(protocol.ErrUnavailable, "runtime storage ownership is unavailable", err)
	}
	return ctx, release, nil
}

func (e *Endpoint) Scope(ctx context.Context) string {
	return e.store.StoreIdentity().Scope(ctx)
}

func (e *Endpoint) invoke(ctx context.Context, name Name, options protocol.CommandOptions, admit func(MethodMeta) (admittedParameters, protocol.Failure)) (result protocol.OperationResult) {
	defer func() { logDefect(ctx, name, result.Failure) }()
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
	size, err := parameters.members.RequestBytes(string(name), options)
	if err != nil {
		return decline(protocol.ProjectError(err))
	}
	extension := method.Meta.handling == pluginExtension
	if size > MaxRPCBodyBytes {
		if extension {
			return decline(projectError(protocol.ErrOperationLimited))
		}
		return decline(projectError(protocol.ErrTooLarge))
	}
	ctx, err = e.authorizeBrowser(ctx, name, parameters.value)
	if err != nil {
		return decline(projectError(err))
	}
	if options.IdempotencyNamespace != "" && options.IdempotencyNamespace != e.Scope(ctx) {
		return decline(protocol.NewFailure(protocol.ErrScopeMismatch, "command scope does not identify this store and caller"))
	}
	if !extension {
		if failure := validateMethodOptions(method.Meta, options); failure != nil {
			return decline(failure)
		}
	}
	if err := method.Meta.checkAudience(ctx); err != nil {
		return decline(projectError(err))
	}
	if err := e.target.checkComponentTarget(ctx, name, parameters.members, parameters.value); err != nil {
		return decline(projectError(err))
	}
	wait := options.WaitBudget()
	publicKey := options.IdempotencyKey
	key := operation.ScopedKey(ctx, publicKey)
	var releaseKey func()
	if publicKey != "" {
		document, err := parameters.members.CanonicalDocument()
		if err != nil {
			return decline(protocol.InvalidParameters(err))
		}
		parameters.fingerprint = e.operationFingerprint(name, document.Bytes())
		before := time.Now()
		releaseKey, err = e.idempotency.Serialize(ctx, key, wait)
		wait = max(0, wait-time.Since(before))
		if errors.Is(err, operation.ErrInProgress) {
			return e.busyCommand(ctx, method, publicKey, parameters.fingerprint)
		}
		if err != nil {
			return failed(projectError(err))
		}
		defer releaseKey()
	}
	if extension {
		var recorded *plugin.Command
		if publicKey != "" {
			record, found, err := e.store.InspectCommand(ctx, key)
			if err != nil {
				return decline(projectError(err))
			}
			if found {
				if failure := checkCommandIntent(record, parameters.fingerprint); failure != nil {
					return failed(failure)
				}
				recorded = record.Plugin
			}
		}

		prepared, err := e.target.resolvePlugin(ctx, method.Meta, parameters.value.(protocol.CallPluginRequest), recorded)
		if err != nil {
			return decline(projectError(err))
		}
		method = prepared
		if failure := validateMethodOptions(method.Meta, options); failure != nil {
			return decline(failure)
		}
	}
	if method.Meta.Kind() == KindStream {
		select {
		case e.streams <- struct{}{}:
			finish := release
			release = func() { <-e.streams; finish() }
			ctx, release = e.target.guardComponentStream(ctx, release)
		default:
			return decline(protocol.NewFailure(protocol.ErrRateLimited, "concurrent stream limit reached"))
		}
	}
	ctx = e.bind(ctx, method, key, parameters.fingerprint)
	if method.run != nil {
		record, err := e.runEvidence(ctx, method, parameters, key, wait, releaseKey)
		if err != nil {
			result = failed(projectError(err))
		} else {
			result = method.runResult(e.Scope(ctx), publicKey, record)
		}
	} else {
		result = e.dispatch(ctx, method, parameters, key, publicKey, wait)
		if publicKey != "" {
			e.store.CommandsChanged()
			if method.Meta.ReturnsDecision() && method.Meta.needsReceipt(result.Failure) {
				return e.withReceipt(ctx, method.Meta, parameters.fingerprint, key, publicKey, result)
			}
		}
	}
	if result.Failure != nil && publicKey != "" {
		result.Failure = e.commandFailure(ctx, key, result.Failure)
	}
	if result.Events == nil {
		return result
	}
	result.Events = ownStream(ctx, method.Meta.Operation(), result.Events, release)
	release = nil
	return result
}

func (meta MethodMeta) needsReceipt(failure protocol.Failure) bool {
	if failure == nil {
		return true
	}
	switch meta.handling {
	case externalCommand:
		return failure.Recorded() || errors.Is(failure, protocol.ErrDispatchUnconfirmed) ||
			errors.Is(failure, protocol.ErrCommandProcessing)
	case pluginCommand:
		return errors.Is(failure, protocol.ErrPluginRefused) || errors.Is(failure, protocol.ErrOutcomeUnknown) ||
			errors.Is(failure, protocol.ErrDispatchUnconfirmed) || errors.Is(failure, protocol.ErrCommandProcessing)
	}
	return false
}

func (e *Endpoint) withReceipt(ctx context.Context, meta MethodMeta, fingerprint, key, publicKey string, result protocol.OperationResult) protocol.OperationResult {
	record, err := e.idempotency.CommittedEvidence(ctx, key)
	// A competing workflow can block this intent before it has a receipt.
	if errors.Is(err, operation.ErrClaimLost) && meta.handling == externalCommand && result.Failure != nil {
		return result
	}
	if err != nil {
		return failed(projectError(err))
	}
	if meta.handling == externalCommand && (result.Failure != nil && !record.External || record.Fingerprint != fingerprint) {
		return result
	}
	result.Receipt = commandReceipt(e.Scope(ctx), publicKey, record)
	if refs := resultReferences(result.Value); refs != nil {
		result.Receipt.Refs = refs
	}
	if result.Receipt.Method != meta.Name.String() || result.Receipt.RequestID == "" {
		return failed(projectError(operation.ErrOutcomeConflict))
	}
	return result
}

// An absent record only establishes non-admission for a definite refusal.
// Content and RPC commands share the same durable reservation.
func (e *Endpoint) commandFailure(ctx context.Context, key string, failure protocol.Failure) protocol.Failure {
	problem := failure.Problem()
	if problem.Recorded != nil || problem.Undecided() {
		return failure
	}
	record, found, err := e.store.InspectCommand(ctx, key)
	switch {
	case err != nil:
		return failure
	case !found:
		return protocol.WithRegistration(failure, false)
	case errors.Is(failure, protocol.ErrKeyConflict):
		if record.Retired() {
			return protocol.WithRegistration(projectError(protocol.ErrCommandRetired), true)
		}
		return protocol.WithRegistration(failure, true)
	case record.Plugin != nil && record.Plugin.Snapshot().Phase.Settled():
		return protocol.WithRegistration(failure, true)
	default:
		return failure
	}
}

// A key created only in the response cannot survive a lost acknowledgement.
func (e *Endpoint) bind(ctx context.Context, method *Method, key, fingerprint string) context.Context {
	ctx = operation.Bind(ctx, e.Scope(ctx), key)
	ctx = operation.Originate(ctx, method.Meta.Name.String())
	if method.Meta.Idempotency() == idempotencyOwnerPlugin {
		ctx = operation.BindPlugin(ctx, key, operation.Identity(ctx), fingerprint)
	}
	return ctx
}

func (e *Endpoint) dispatch(ctx context.Context, method *Method, parameters admittedParameters, key, publicKey string, wait time.Duration) protocol.OperationResult {
	policy := method.Meta.Idempotency()
	if policy.ReplaysResponse() {
		return e.replayOperation(ctx, method, parameters, key, wait)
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
	if method.Meta.Kind() == KindStream && raw.events == nil {
		return failed(runtimeProduced("a missing event stream", fmt.Errorf("%s requires an observation", method.Meta.Name)))
	}
	return protocol.OperationResult{Value: raw.value, Events: e.target.validateEvents(ctx, method.Meta, raw.events)}
}

func (s *Handler) validateEvents(ctx context.Context, method MethodMeta, events iter.Seq2[any, error]) iter.Seq2[any, error] {
	if events == nil {
		return nil
	}
	return func(yield func(any, error) bool) {
		fail := func(failure protocol.Failure) {
			logDefect(ctx, method.Name, failure)
			yield(nil, protocol.NewStreamError(failure, operation.RequestID(ctx), method.Operation() == OperationSubscription))
		}
		for event, err := range events {
			if cause := streamCancellation(ctx, method.Operation()); cause != nil {
				yield(nil, cause)
				return
			}
			if err != nil {
				fail(projectError(err))
				return
			}
			if err := s.checkComponentAccess(ctx); err != nil {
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
		if cause := streamCancellation(ctx, method.Operation()); cause != nil {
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
	case options.IdempotencyKey != "" && !method.Idempotency().Replays():
		return protocol.NewFailure(protocol.ErrInvalidParams, "this operation does not accept an idempotency key")
	case options.IdempotencyKey == "" && method.RequiresCommand():
		return protocol.NewFailure(protocol.ErrInvalidParams, "this command requires an idempotency key retained by its caller")
	}
	return nil
}

func failed(failure protocol.Failure) protocol.OperationResult {
	return protocol.OperationResult{Failure: failure}
}

func (e *Endpoint) Call[Params, Response any](
	ctx context.Context,
	name Name,
	parameters Params,
	options protocol.CommandOptions,
) (Response, error) {
	return e.Invoke(ctx, name, parameters, options).Response[Response](name.String())
}

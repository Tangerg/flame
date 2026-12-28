package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	CommandsGet    Name = "commands.get"
	CommandsRetire Name = "commands.retire"
)

func registerCommands(registry *Registry) {
	registry.query(MethodMeta{Name: CommandsGet, GoName: "GetCommand", Errors: []protocol.ProblemKind{protocol.ErrLookupForbidden}}, registry.getCommand)
	registry.command[*protocol.Retirement](MethodMeta{Name: CommandsRetire, GoName: "RetireCommand"}, atomicReplay((*handler).retireCommand))
}

func validateLookupKey(key string) error {
	err := protocol.ValidateIdempotencyKey(key)
	if err == nil && runs.ReservedCommandKey(key) {
		err = errors.New("reserved command key")
	}
	if err == nil {
		return nil
	}
	return protocol.InvalidParameters(&protocol.ConstraintError{Fields: []protocol.FieldError{{Field: "/key", Detail: err.Error()}}})
}

func (registry *Registry) getCommand(s *handler, ctx context.Context, in protocol.GetCommandRequest) (*protocol.CommandLookup, error) {
	if err := validateLookupKey(in.Key); err != nil {
		return nil, err
	}
	key := operation.ScopedKey(ctx, in.Key)
	scope := s.Store.StoreIdentity().Scope(ctx)
	include := in.IncludeResult == nil || *in.IncludeResult
	if source := in.Component; source != nil {
		_, backend := operation.ActorFrom(ctx)
		_, component := operation.ComponentFrom(ctx)
		if backend || component || operation.GrantFrom(ctx) != nil || include {
			return nil, protocol.ErrLookupForbidden
		}
		key = operation.ComponentKey(source.InstallationID, source.Release, source.ComponentID, source.ContextDigest, in.Key)
		scope = s.Store.StoreIdentity().ComponentScope(source.InstallationID, source.Release, source.ComponentID, source.ContextDigest)
	}
	var deadline <-chan time.Time
	if in.WaitMs > 0 {
		timer := time.NewTimer(time.Duration(in.WaitMs) * time.Millisecond)
		defer timer.Stop()
		deadline = timer.C
	}
	for {
		var changed <-chan struct{}
		if deadline != nil {
			changed = s.Store.NextCommandChange()
		}
		record, found, err := s.Store.InspectCommand(ctx, key)
		if err != nil {
			return nil, err
		}
		result := &protocol.CommandLookup{Key: in.Key, State: protocol.LookupAbsent}
		if found {
			if err := registry.presentCommand(s, ctx, result, record, key, scope, include); err != nil {
				return nil, err
			}
			if in.Component != nil {
				// A host may attest an original decision after removal, never
				// read another principal's references, diagnostics or result.
				if result.Receipt != nil {
					result.Receipt.Refs = nil
				}
				if result.Body != nil {
					result.Body.Refs = nil
					if result.Body.State == protocol.BodyNotRequested {
						result.Body.State = protocol.BodyRedacted
					}
				}
				if failure := result.Rejection; failure != nil {
					result.Rejection = &protocol.FailureData{Code: failure.Code, Recorded: new(true), Recovery: failure.Recovery}
				}
			}
		}
		if deadline == nil || (result.State != protocol.LookupAbsent && result.State != protocol.LookupProcessing && result.Outcome != protocol.DecisionPending) {
			return result, nil
		}
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-changed:
		case <-deadline:
			deadline = nil
		}
	}
}

func commandReceipt(scope, key string, record operation.CommandEvidence) *protocol.Receipt {
	receipt := &protocol.Receipt{Key: key, Scope: scope, Method: record.Method, RequestID: record.RequestID, DecidedAt: record.DecidedAt,
		LookupUntil: record.LookupUntil}
	if record.Plugin != nil && !record.Retired() {
		command := record.Plugin.Snapshot()
		receipt.Operation = command.Method
		receipt.Source = new(presentBindingSource(command.Source))
	}
	return receipt
}

func CommandDecision(receipt protocol.Receipt, value any, err error) (*protocol.CommandDecision, error) {
	if err != nil {
		return receipt.FailureDecision(projectError(err))
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return &protocol.CommandDecision{Receipt: receipt, State: protocol.DecisionDone, Value: encoded}, nil
}

func (registry *Registry) presentCommand(s *handler, ctx context.Context, lookup *protocol.CommandLookup, record operation.CommandEvidence, key, scope string, include bool) error {
	if record.Expired {
		lookup.State = protocol.LookupExpired
		return nil
	}
	if record.RunOperation != "" {
		return registry.presentRunCommand(lookup, record, scope, include)
	}
	receipt := commandReceipt(scope, lookup.Key, record)
	lookup.Receipt = receipt
	var outcome storedOutcome
	switch {
	case s.Store.ActiveDispatch(record.AwaitedDispatch(key)) != nil:
		lookup.State = protocol.LookupAccepted
		lookup.Outcome = protocol.DecisionPending
		lookup.Body = &protocol.CommandBody{State: protocol.BodyPending, Refs: receipt.Refs}
		return nil
	case record.Retired():
		lookup.State = protocol.LookupRetired
		lookup.Outcome = protocol.DecisionRetired
		lookup.Receipt = nil
		lookup.Retirement = &protocol.Retirement{Key: lookup.Key, RetiredAt: record.RetiredAt, Prior: protocol.PriorAbsent}
		lookup.Body = &protocol.CommandBody{State: protocol.BodyRedacted}
		return nil
	case record.Plugin != nil:
		return s.presentPluginCommand(ctx, lookup, record.Plugin.Snapshot(), include)
	case len(record.Payload) == 0:
		if record.External {
			method, ok := registry.lookup(Name(record.Method))
			if !ok || method.Meta.handling != externalCommand {
				return operation.ErrOutcomeConflict
			}
			lookup.State = protocol.LookupAccepted
			lookup.Outcome = protocol.DecisionUnconfirmed
			lookup.Body = &protocol.CommandBody{State: protocol.BodyNotRequested, Refs: receipt.Refs}
			if include {
				decision, err := CommandDecision(*receipt, nil, protocol.ErrDispatchUnconfirmed)
				if err != nil {
					return err
				}
				lookup.Decision = decision
				lookup.Body.State = protocol.BodyIncluded
			}
			return nil
		}
		lookup.State = protocol.LookupProcessing
		lookup.Receipt = nil
		return nil
	case record.Method == stageMethod.String():
		outcome.Value = record.Payload
	default:
		if err := decodeStoredJSON(record.Payload, &outcome); err != nil {
			return err
		}
	}
	if outcome.Problem != nil && record.External {
		failure, err := protocol.DecodeRecordedFailure(*outcome.Problem)
		if err != nil {
			return err
		}
		decision, err := CommandDecision(*receipt, nil, failure)
		if err != nil {
			return err
		}
		lookup.State = protocol.LookupAccepted
		lookup.Outcome = decision.State
		lookup.Body = &protocol.CommandBody{State: protocol.BodyNotRequested, Refs: receipt.Refs}
		if include {
			lookup.Decision = decision
			lookup.Body.State = protocol.BodyIncluded
		}
		return nil
	}
	if outcome.Problem != nil {
		lookup.State = protocol.LookupRejected
		lookup.Rejection = outcome.Problem
		lookup.Rejection.Recorded = new(true)
		return nil
	}
	if len(outcome.Value) == 0 || receipt.Method == "" || receipt.RequestID == "" {
		return errors.New("incomplete stored command evidence")
	}
	lookup.State = protocol.LookupAccepted
	lookup.Outcome = protocol.DecisionDone
	if scope != s.Store.StoreIdentity().Scope(ctx) {
		lookup.Body = &protocol.CommandBody{State: protocol.BodyRedacted}
		return nil
	}
	switch Name(receipt.Method) {
	case HostAcquire, HostOpenRealm:
		var ref protocol.Ref
		if err := decodeStoredJSON(outcome.Value, &ref); err != nil {
			return err
		}
		receipt.Refs = []protocol.Ref{ref}
		lookup.Body = &protocol.CommandBody{State: protocol.BodyRedacted, Refs: receipt.Refs}
		return nil
	case stageMethod:
		stage, err := presentStaging(scope, lookup.Key, record)
		if err != nil {
			return err
		}
		receipt.Refs = stage.Receipt.Refs
	default:
		method, ok := registry.lookup(Name(receipt.Method))
		if !ok {
			return operation.ErrOutcomeConflict
		}
		value, err := outcome.result(ctx, s.Store, method.Meta, include)
		if err != nil {
			return err
		}
		if refs := resultReferences(value); refs != nil {
			receipt.Refs = refs
		}
	}
	if err := checkReceiptContent(ctx, s.Store, receipt.Refs); errors.Is(err, protocol.ErrContentGone) {
		lookup.Body = &protocol.CommandBody{State: protocol.BodyExpired, Refs: receipt.Refs}
		return nil
	} else if err != nil {
		return err
	}
	lookup.Body = &protocol.CommandBody{State: protocol.BodyNotRequested, Refs: receipt.Refs}
	if include {
		lookup.Body.State = protocol.BodyIncluded
		lookup.Decision = &protocol.CommandDecision{State: lookup.Outcome, Receipt: *receipt, Value: outcome.Value}
	}
	return nil
}

// presentPluginCommand asks the plugin for the reply, and for the end of a
// command whose end Runtime has not learned.
func (s *handler) presentPluginCommand(ctx context.Context, lookup *protocol.CommandLookup, command plugin.CommandRecord, include bool) error {
	lookup.State = protocol.LookupAccepted
	lookup.Body = &protocol.CommandBody{State: protocol.BodyNotRequested}
	if include {
		lookup.Body.State = protocol.BodyRedacted
	}
	observed := plugins.CommandReceipt{Phase: command.Phase}
	if include || !command.Phase.Settled() {
		read, err := s.PluginCalls.Receipt(ctx, command)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err != nil && !errors.Is(err, plugin.ErrCommandUnconfirmed) {
			return err
		}
		if err == nil {
			observed = read
		}
	}
	if observed.End == nil {
		switch observed.Phase {
		case plugin.CommandSucceeded:
			lookup.Outcome = protocol.DecisionDone
		case plugin.CommandFailed:
			lookup.Outcome = protocol.DecisionFailed
		default:
			lookup.Outcome = protocol.DecisionUnconfirmed
		}
		return nil
	}
	output, failure := observed.End.Result()
	value, failure := pluginResult(protocol.InvocationTarget{Source: *lookup.Receipt.Source, Operation: lookup.Receipt.Operation}, output, failure)
	decision, err := CommandDecision(*lookup.Receipt, value, failure)
	if err != nil {
		return err
	}
	lookup.Outcome = decision.State
	if include {
		lookup.Body.State = protocol.BodyIncluded
		lookup.Decision = decision
	}
	return nil
}

func (s *handler) retireCommand(ctx context.Context, in protocol.RetireCommandRequest, outcome atomicOutcome) error {
	target := operation.ScopedKey(ctx, in.Key)
	id := operation.Identity(operation.Bind(ctx, s.Store.StoreIdentity().Scope(ctx), target))
	if err := validateLookupKey(in.Key); err != nil {
		return err
	}
	if id == operation.Identity(ctx) {
		return protocol.ErrInvalidParams
	}
	record, found, err := s.Store.InspectCommand(ctx, target)
	if err != nil {
		return err
	}
	if found && record.Plugin == nil {
		return protocol.ErrKeyConflict
	}
	// The target fence and the command that installed it must commit in one
	// transaction, which a command that was sent under the key refuses.
	receipt := func(ctx context.Context, write func(context.Context) (struct{}, error)) error {
		return outcome.complete.Commit(ctx, func(tx context.Context) ([]byte, error) {
			previous, found, err := s.Store.InspectCommand(tx, target)
			if err != nil {
				return nil, err
			}
			prior := protocol.PriorAbsent
			if found {
				if previous.Plugin == nil {
					return nil, protocol.ErrKeyConflict
				}
				prior = protocol.PriorAlreadyRetired
			}
			if _, err := write(tx); err != nil {
				return nil, err
			}
			fence, found, err := s.Store.InspectCommand(tx, target)
			if err != nil {
				return nil, err
			}
			if !found || fence.RetiredAt.IsZero() {
				return nil, errors.New("missing durable retirement")
			}
			return encodeAtomicResult(outcome.method, &protocol.Retirement{Key: in.Key, RetiredAt: fence.RetiredAt, Prior: prior})
		})
	}
	err = s.PluginCalls.RetireCommand(operation.BindPlugin(ctx, target, id, id), id, receipt)
	switch {
	case errors.Is(err, plugin.ErrCommandUnconfirmed):
		return protocol.ErrDispatchUnconfirmed
	case errors.Is(err, plugin.ErrCommandConflict):
		return protocol.ErrKeyConflict
	case err != nil:
		return err
	}
	return nil
}

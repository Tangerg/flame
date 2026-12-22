package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"reflect"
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
	registry.command(MethodMeta{Name: CommandsRetire, GoName: "RetireCommand", Result: reflect.TypeFor[*protocol.Retirement]()}, atomicReplay((*Handler).retireCommand))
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

func (registry *Registry) getCommand(s *Handler, ctx context.Context, in protocol.GetCommandRequest) (*protocol.CommandLookup, error) {
	if err := validateLookupKey(in.Key); err != nil {
		return nil, err
	}
	key := operation.ScopedKey(ctx, in.Key)
	scope := s.storeIdentity.Scope(ctx)
	include := in.IncludeResult == nil || *in.IncludeResult
	if source := in.Component; source != nil {
		_, backend := operation.ActorFrom(ctx)
		_, component := operation.ComponentFrom(ctx)
		if backend || component || operation.GrantFrom(ctx) != nil || include {
			return nil, protocol.ErrLookupForbidden
		}
		key = operation.ComponentKey(source.InstallationID, source.Release, source.ComponentID, source.ContextDigest, in.Key)
		scope = s.storeIdentity.ComponentScope(source.InstallationID, source.Release, source.ComponentID, source.ContextDigest)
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
			changed = s.commands.NextCommandChange()
		}
		record, found, err := s.commands.InspectCommand(ctx, key)
		if err != nil {
			return nil, err
		}
		result := &protocol.CommandLookup{Key: in.Key, State: "absent"}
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
					result.Rejection = &protocol.FailureData{Code: failure.Code, Message: "component command rejected", Recorded: new(true), Recovery: failure.Recovery}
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

// Endpoint serializes each key. Consult the run ledger before touching
// consumable input, a changed condition, or an already answered request.
func (s *Handler) admitRunCommand(ctx context.Context, op runs.CommandOperation, admit func(*runs.CommandIdentity) error) (operation.CommandEvidence, error) {
	var empty operation.CommandEvidence
	identity, ok := commandIdentityFrom(ctx)
	if !ok {
		return empty, protocol.ErrInvalidParams
	}
	record, err := s.runs.LookupCommandAcceptance(ctx, identity.key)
	if err != nil {
		return empty, err
	}
	if record.Conflicts(op, identity.fingerprint) {
		return empty, protocol.ErrKeyConflict
	}
	if _, accepted := record.Accepted(); !accepted {
		if err := admit(&runs.CommandIdentity{Key: identity.key, Fingerprint: identity.fingerprint, RequestID: operation.OriginatingCommand(ctx).RequestID}); err != nil {
			return empty, err
		}
	}
	evidence, found, err := s.commands.InspectCommand(ctx, identity.key)
	if err != nil {
		return empty, err
	}
	if !found {
		return empty, operation.ErrClaimLost
	}
	if evidence.Removed {
		return empty, protocol.WithRegistration(protocol.ProjectError(protocol.ErrHistoryChanged), true)
	}
	return evidence, nil
}

func commandReceipt(scope, key string, record operation.CommandEvidence) *protocol.Receipt {
	receipt := &protocol.Receipt{Key: key, Scope: scope, Method: record.Method, RequestID: record.RequestID, DecidedAt: record.DecidedAt,
		LookupUntil: record.LookupUntil}
	if record.Plugin != nil && record.Plugin.HasBinding() {
		captured := record.Plugin.Snapshot()
		receipt.Operation = captured.Method
		receipt.Source = &protocol.Source{
			InstallationID: captured.Provider.InstallationID.String(), Release: captured.Provider.Digest.String(),
			ContributionID: captured.Contribution.String(), Contract: record.Plugin.ContractReference(),
			ContractDigest: captured.Contract.Digest().String(),
		}
	}
	if record.RunOperation != "" {
		receipt.Refs = []protocol.Ref{{Type: "Session", ID: record.SessionID}, {Type: "Run", ID: record.RunID}}
		if record.UserItemID != "" {
			receipt.Refs = append(receipt.Refs, protocol.Ref{Type: "Item", ID: record.UserItemID})
		}
		switch runs.CommandOperation(record.RunOperation) {
		case runs.CommandStartOpening:
			receipt.Method = RunsStart.String()
		case runs.CommandResumeOpening:
			receipt.Method = RunsRespond.String()
		case runs.CommandSteerInput:
			receipt.Method = RunsSteer.String()
		}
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

func (registry *Registry) presentCommand(s *Handler, ctx context.Context, lookup *protocol.CommandLookup, record operation.CommandEvidence, key, scope string, include bool) error {
	if record.Expired {
		lookup.State = "expired"
		return nil
	}
	receipt := commandReceipt(scope, lookup.Key, record)
	lookup.Receipt = receipt
	var outcome storedOutcome
	switch {
	case record.AwaitingDispatchResult() && s.commands.ActiveDispatch(key) != nil:
		lookup.State = protocol.LookupAccepted
		lookup.Outcome = protocol.DecisionPending
		lookup.Body = &protocol.CommandBody{State: protocol.BodyPending, Refs: receipt.Refs}
		return nil
	case record.RunOperation != "":
		if record.Removed {
			lookup.State = "accepted"
			lookup.Outcome = "done"
			lookup.Body = &protocol.CommandBody{State: "expired", Refs: receipt.Refs}
			return nil
		}
		var value any
		switch runs.CommandOperation(record.RunOperation) {
		case runs.CommandStartOpening:
			reply, err := startAdmission(record)
			if err != nil {
				return err
			}
			value = reply
		case runs.CommandResumeOpening:
			reply, err := responseAdmission(record)
			if err != nil {
				return err
			}
			value = reply
		case runs.CommandSteerInput:
			accepted, err := inputAdmission(record)
			if err != nil {
				return err
			}
			value = accepted
		default:
			return protocol.ErrInvalidParams
		}
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		outcome.Value = data
	case record.Plugin != nil:
		// A captured provider is the sole owner of its receipt body.
		lookup.State = "accepted"
		phase := record.Plugin.Snapshot().Phase
		call := receipt.Source != nil && (receipt.Method == PluginsCall.String() || receipt.Method == PluginsStream.String())
		var reply *plugins.CommandReply
		if call && (phase == plugin.CommandDispatched || include && phase.Settled()) {
			observed, err := s.pluginCalls.Receipt(ctx, record.Plugin, receipt.Method == PluginsStream.String())
			switch {
			case ctx.Err() != nil:
				return context.Cause(ctx)
			case err == nil:
				phase, reply = observed.Phase, observed.Reply
			case !errors.Is(err, plugin.ErrUnavailable) && !errors.Is(err, plugin.ErrCommandUnconfirmed) && !errors.Is(err, plugin.ErrReceiptUnavailable):
				return err
			}
		}
		switch phase {
		case plugin.CommandRetired:
			lookup.State = "retired"
			lookup.Outcome = "retired"
			lookup.Retirement = &protocol.Retirement{Key: lookup.Key, RetiredAt: record.RetiredAt, Prior: "prepared"}
			if !record.Plugin.HasBinding() {
				lookup.Receipt = nil
				lookup.Retirement.Prior = "absent"
			}
		case plugin.CommandPrepared:
			lookup.State = "processing"
			lookup.Receipt = nil
			return nil
		case plugin.CommandSucceeded:
			lookup.Outcome = "done"
		case plugin.CommandRefused:
			lookup.Outcome = "failed"
		case plugin.CommandDispatched:
			lookup.Outcome = protocol.DecisionUnconfirmed
		default:
			return errors.New("command has an unknown plugin phase")
		}
		lookup.Body = &protocol.CommandBody{State: protocol.BodyRedacted}
		if lookup.State != protocol.LookupAccepted || !call {
			return nil
		}
		if !include {
			lookup.Body.State = protocol.BodyNotRequested
			return nil
		}
		if reply == nil {
			return nil
		}
		target := protocol.InvocationTarget{Source: *receipt.Source, Operation: receipt.Operation}
		value, err := pluginResult(target, reply.Output, reply.Refusal)
		decision, err := CommandDecision(*receipt, value, err)
		if err != nil {
			return err
		}
		lookup.Body.State = "included"
		lookup.Decision = decision
		return nil
	case record.Refusal != nil:
		problem := projectError(wireCancellationError(record.Refusal)).Problem()
		outcome.Problem = &problem
	case len(record.Payload) == 0:
		if record.External {
			method, ok := registry.lookup(Name(record.Method))
			if !ok || method.dispatchLoss == nil {
				return operation.ErrOutcomeConflict
			}
			lookup.State = protocol.LookupAccepted
			lookup.Outcome = protocol.DecisionUnconfirmed
			lookup.Body = &protocol.CommandBody{State: protocol.BodyNotRequested, Refs: receipt.Refs}
			if include {
				decision, err := CommandDecision(*receipt, nil, method.dispatchLoss)
				if err != nil {
					return err
				}
				lookup.Decision = decision
				lookup.Body.State = protocol.BodyIncluded
			}
			return nil
		}
		lookup.State = "processing"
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
		lookup.State = "rejected"
		lookup.Rejection = outcome.Problem
		lookup.Rejection.Recorded = new(true)
		return nil
	}
	if len(outcome.Value) == 0 || receipt.Method == "" || receipt.RequestID == "" {
		return errors.New("incomplete stored command evidence")
	}
	lookup.State = "accepted"
	lookup.Outcome = "done"
	if scope != s.storeIdentity.Scope(ctx) {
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
		lookup.Body = &protocol.CommandBody{State: "redacted", Refs: receipt.Refs}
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
		value, err := outcome.result(ctx, s.content, method.Meta, include)
		if err != nil {
			return err
		}
		if refs := resultReferences(value); refs != nil {
			receipt.Refs = refs
		}
	}
	if err := checkReceiptContent(ctx, s.content, receipt.Refs); errors.Is(err, protocol.ErrContentGone) {
		lookup.Body = &protocol.CommandBody{State: protocol.BodyExpired, Refs: receipt.Refs}
		return nil
	} else if err != nil {
		return err
	}
	lookup.Body = &protocol.CommandBody{State: "notRequested", Refs: receipt.Refs}
	if include {
		lookup.Body.State = "included"
		lookup.Decision = &protocol.CommandDecision{State: lookup.Outcome, Receipt: *receipt, Value: outcome.Value}
	}
	return nil
}

func (s *Handler) retireCommand(ctx context.Context, in protocol.RetireCommandRequest, outcome atomicOutcome) error {
	target := operation.ScopedKey(ctx, in.Key)
	id := operation.Identity(operation.Bind(ctx, s.storeIdentity.Scope(ctx), target))
	if err := validateLookupKey(in.Key); err != nil {
		return err
	}
	if id == operation.Identity(ctx) {
		return protocol.ErrInvalidParams
	}
	record, found, err := s.commands.InspectCommand(ctx, target)
	if err != nil {
		return err
	}
	if found && record.Plugin == nil {
		return protocol.ErrKeyConflict
	}
	// Frame serializes retirement with the first dispatch. The target fence
	// and the command that installed it must commit in that same transaction.
	receipt := func(ctx context.Context, write func(context.Context) (struct{}, error)) error {
		return outcome.complete.Commit(ctx, func(tx context.Context) ([]byte, error) {
			previous, found, err := s.commands.InspectCommand(tx, target)
			if err != nil {
				return nil, err
			}
			prior := protocol.PriorAbsent
			if found {
				if previous.Plugin == nil {
					return nil, protocol.ErrKeyConflict
				}
				prior = protocol.PriorPrepared
				if !previous.RetiredAt.IsZero() {
					prior = protocol.PriorAlreadyRetired
				}
			}
			if _, err := write(tx); err != nil {
				return nil, err
			}
			fence, found, err := s.commands.InspectCommand(tx, target)
			if err != nil {
				return nil, err
			}
			if !found || fence.RetiredAt.IsZero() {
				return nil, errors.New("missing durable retirement")
			}
			return encodeAtomicResult(outcome.method, &protocol.Retirement{Key: in.Key, RetiredAt: fence.RetiredAt, Prior: prior})
		})
	}
	err = s.pluginCalls.RetireCommand(operation.BindPlugin(ctx, target, id, id), id, receipt)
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

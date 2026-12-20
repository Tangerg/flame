package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"reflect"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	CommandsGet      Name = "commands.get"
	CommandsRetire   Name = "commands.retire"
	maxCommandWaitMs      = 30000
)

func registerCommands(registry *Registry) {
	registry.query(MethodMeta{Name: CommandsGet, GoName: "GetCommand"}, (*Handler).GetCommand)
	registry.requiredReplayCommand(MethodMeta{Name: CommandsRetire, GoName: "RetireCommand", Result: reflect.TypeFor[*protocol.Retirement](),
		Errors: []string{protocol.ErrDispatchUnconfirmed.Error()}}, atomicReplay((*Handler).retireCommand))
}

func validLookupKey(key string) bool {
	return protocol.ValidateIdempotencyKey(key) == nil && !runs.ReservedCommandKey(key)
}

func (s *Handler) GetCommand(ctx context.Context, in protocol.GetCommandRequest) (*protocol.CommandLookup, error) {
	if !validLookupKey(in.Key) || in.WaitMs < 0 || in.WaitMs > maxCommandWaitMs {
		return nil, protocol.ErrInvalidParams
	}
	key := operation.ScopedKey(ctx, in.Key)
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
			if err := s.presentCommand(result, record, in.IncludeResult == nil || *in.IncludeResult); err != nil {
				return nil, err
			}
		}
		if deadline == nil || (result.State != "absent" && result.State != "processing") {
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
		return empty, protocol.ErrIdempotencyConflict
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

func (s *Handler) presentCommand(lookup *protocol.CommandLookup, record operation.CommandEvidence, include bool) error {
	if record.Expired {
		lookup.State = "expired"
		return nil
	}
	receipt := commandReceipt(s.scope, lookup.Key, record)
	lookup.Receipt = receipt
	var outcome storedOutcome
	switch {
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
		// The provider owns the private reply. Disclose only its verified
		// outcome, without invoking the provider or copying the reply.
		lookup.State = "accepted"
		switch record.Plugin.Snapshot().Phase {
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
			lookup.Outcome = "unconfirmed"
		default:
			return errors.New("command has an unknown plugin phase")
		}
		lookup.Body = &protocol.CommandBody{State: "redacted"}
		return nil
	case record.Refusal != nil:
		problem := projectError(record.Refusal).Problem()
		outcome.Problem = &problem
	case len(record.Payload) == 0:
		lookup.State = "processing"
		lookup.Receipt = nil
		return nil
	case record.Method == stageMethod.String():
		decision, err := presentStaging(s.scope, lookup.Key, record)
		if err != nil {
			return err
		}
		*receipt = decision.Receipt
		outcome.Value = record.Payload
	default:
		if err := decodeStoredJSON(record.Payload, &outcome); err != nil {
			return err
		}
	}
	if outcome.Problem != nil {
		lookup.State = "rejected"
		lookup.Rejection = outcome.Problem
		return nil
	}
	if len(outcome.Value) == 0 || receipt.Method == "" || receipt.RequestID == "" {
		return errors.New("incomplete stored command evidence")
	}
	lookup.State = "accepted"
	lookup.Outcome = "done"
	lookup.Body = &protocol.CommandBody{State: "notRequested", Refs: receipt.Refs}
	if receipt.Method == MCPAuthorizationAttemptsCreate.String() {
		lookup.Body.State = "secret"
		return nil
	}
	if include {
		lookup.Body.State = "included"
		lookup.Decision = &protocol.CommandDecision{State: lookup.Outcome, Receipt: *receipt, Value: outcome.Value}
	}
	return nil
}

func (s *Handler) retireCommand(ctx context.Context, in protocol.RetireCommandRequest, outcome atomicOutcome) error {
	target := operation.ScopedKey(ctx, in.Key)
	id := operation.Identity(operation.Bind(ctx, s.scope, target))
	if !validLookupKey(in.Key) || id == operation.Identity(ctx) {
		return outcome.settleRefusal(ctx, protocol.ErrInvalidParams)
	}
	record, found, err := s.commands.InspectCommand(ctx, target)
	if err != nil {
		return err
	}
	if found && record.Plugin == nil {
		return outcome.settleRefusal(ctx, protocol.ErrIdempotencyConflict)
	}
	// Frame serializes retirement with the first dispatch. The target fence
	// and the command that installed it must commit in that same transaction.
	receipt := func(ctx context.Context, write func(context.Context) (struct{}, error)) error {
		return outcome.complete.Commit(ctx, func(tx context.Context) ([]byte, error) {
			previous, found, err := s.commands.InspectCommand(tx, target)
			if err != nil {
				return nil, err
			}
			prior := "absent"
			if found {
				if previous.Plugin == nil {
					return nil, protocol.ErrIdempotencyConflict
				}
				prior = "prepared"
				if !previous.RetiredAt.IsZero() {
					prior = "alreadyRetired"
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
	err = s.pluginCalls.RetireCommand(operation.BindPlugin(ctx, target, id), id, receipt)
	switch {
	case errors.Is(err, plugin.ErrCommandUnconfirmed):
		return outcome.settleRefusal(ctx, protocol.ErrDispatchUnconfirmed)
	case errors.Is(err, plugin.ErrCommandConflict):
		return outcome.settleRefusal(ctx, protocol.ErrIdempotencyConflict)
	case err != nil:
		return err
	}
	return nil
}

package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type pluginCallUseCases interface {
	Audience(string, frame.Method) plugins.Audience
	RenderSessionMarkdown(context.Context, identity.SessionID, []byte) (string, error)
	Receipt(context.Context, *plugin.Command, bool) (plugins.CommandReceipt, error)
	RetireCommand(context.Context, string, operation.Reply[struct{}]) error
	Invalidate(context.Context, plugin.ContributionSource, operation.Reply[struct{}]) error
	Prepare(context.Context, plugins.CallRequest, plugins.Delivery) (plugins.Call, error)
}

func (s *Handler) GetPluginContract(ctx context.Context, in protocol.GetPluginContractRequest) (*protocol.ContractDoc, error) {
	source, err := parseContributionSource(in.Source)
	if err != nil {
		return nil, err
	}
	contract, err := s.plugins.Contract(ctx, source)
	if err != nil {
		return nil, bindingError(err, protocol.ErrContractInvalid)
	}
	doc := &protocol.ContractDoc{Source: in.Source}
	methods := contract.Methods()
	operations, err := s.describePluginOperations(ctx, in.Source, contract)
	if err != nil {
		return nil, err
	}
	for i, method := range methods {
		descriptor := method.Descriptor()
		op := operations[i]
		doc.Signatures = append(doc.Signatures, protocol.Signature{Source: in.Source, Operation: op, Input: descriptor.Input, Output: descriptor.Output, Chunk: descriptor.Stream})
	}
	body, err := json.Marshal(doc.Signatures)
	if err != nil {
		return nil, err
	}
	if len(body) > MaxRPCBodyBytes/2 {
		content, err := s.publishContent(ctx, protocol.ContentContract, "signatures.json", "application/json", body)
		if err != nil {
			return nil, err
		}
		content.Source = &in.Source
		doc.Content = &content
		doc.Signatures = nil
	}
	return doc, nil
}

func (s *Handler) describePluginOperations(ctx context.Context, source protocol.Source, contract *plugincontract.Capability) ([]protocol.PluginOperation, error) {
	parsed, err := parseContributionSource(source)
	if err != nil {
		return nil, err
	}
	reason := ""
	if !allowsProfessionalCalls(ctx) || !componentAllowsSource(ctx, source) {
		reason = protocol.ErrAudienceForbidden.Code()
	} else if err := s.plugins.CheckActive(ctx, parsed); err != nil {
		switch {
		case errors.Is(err, plugin.ErrNotFound), errors.Is(err, plugin.ErrStale):
			reason = protocol.ErrSourceChanged.Code()
		case errors.Is(err, plugin.ErrDisabled), errors.Is(err, plugin.ErrUnavailable):
			reason = protocol.ErrPluginUnavailable.Code()
		default:
			return nil, err
		}
	}
	return presentAllOrError(contract.Methods(), func(method frame.Method) (protocol.PluginOperation, error) {
		return describePluginOperation(s.pluginCalls.Audience(contract.Config().Reference, method), source, contract, method, reason)
	})
}

func describePluginOperation(audience plugins.Audience, source protocol.Source, contract *plugincontract.Capability, method frame.Method, reason string) (protocol.PluginOperation, error) {
	op := protocol.PluginOperation{Name: method.Name(), Kind: string(method.Kind()), Target: method.Target(), Delivery: "single", Resume: "none"}
	if method.Streaming() {
		op.Delivery = "stream"
	}
	op.Audience = string(audience)
	if audience == plugins.Host {
		reason = protocol.ErrAudienceForbidden.Code()
	}
	if contract.SnapshotStream(method.Name()) {
		op.Resume = "snapshot"
	}
	if reason != "" {
		op.Budget = protocol.OperationBudget{Availability: "unavailable", Reason: reason}
		return op, nil
	}
	budget, err := pluginBudget(source, method)
	if err != nil {
		return op, err
	}
	op.Budget = budget
	op.Callable = budget.Availability != "unavailable"
	return op, nil
}

func (s *Handler) preparePlugin(ctx context.Context, in protocol.CallPluginRequest, delivery plugins.Delivery) (plugins.Call, error) {
	source, err := parseContributionSource(in.Source)
	if err != nil {
		return nil, err
	}
	contract, err := s.plugins.Contract(ctx, source)
	if err != nil {
		return nil, wirePluginError(err)
	}
	method, ok := contract.Method(in.Operation)
	if !ok {
		return nil, protocol.ErrOperationUnknown
	}
	if s.pluginCalls.Audience(contract.Config().Reference, method) == plugins.Professional {
		budget, err := pluginBudget(in.Source, method)
		if err != nil {
			return nil, err
		}
		if len(in.Input) > budget.RequestBytes || budget.Availability == "unavailable" {
			return nil, protocol.ErrOperationLimited
		}
	}
	input, err := framevalue.ParseJSON(in.Input)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	request := plugins.CallRequest{Installation: source.Installation, Digest: source.Release, Contribution: source.Contribution, Contract: contract, Method: in.Operation, Target: in.Target, Input: input}
	call, err := s.pluginCalls.Prepare(ctx, request, delivery)
	if err != nil {
		return nil, wirePluginError(err)
	}
	if err := s.authorizePluginTarget(ctx, in.Target); err != nil {
		return nil, err
	}
	return call, nil
}

func pluginResult(target protocol.InvocationTarget, result framevalue.JSON, err error) (*protocol.PluginOutput, error) {
	if errors.Is(err, plugin.ErrCommandUnconfirmed) {
		return nil, wirePluginError(err)
	}
	if refusal, ok := frame.RefusalOf(err); ok {
		return nil, protocol.ProviderRefusal(protocol.PluginFailure{Source: target.Source, Operation: target.Operation, PluginCallFailure: protocol.PluginCallFailure{Code: refusal.Code, Message: refusal.Message}})
	}
	if err != nil {
		return nil, wirePluginError(err)
	}
	return &protocol.PluginOutput{Output: result.Bytes()}, nil
}

func (e *Endpoint) executePlugin(ctx context.Context, method *Method, in protocol.CallPluginRequest, publicKey string, wait time.Duration) rawResult {
	call := method.plugin
	if method.Meta.Kind == kindUnary && call.Kind() == frame.Command {
		return e.invokePluginCommand(ctx, call, in.InvocationTarget, wait)
	}
	opened, err := call.Open(ctx)
	if err != nil {
		return rawResult{err: wirePluginError(err)}
	}
	if method.Meta.Kind == kindUnary {
		return invokeUnaryPlugin(opened, in.InvocationTarget)
	}
	start := &protocol.PluginStart{InvocationTarget: in.InvocationTarget}
	key := operation.OriginatingCommand(ctx).PluginKey
	if call.Kind() == frame.Command {
		record, err := e.idempotency.CommittedEvidence(ctx, key)
		if err != nil {
			return rawResult{err: err}
		}
		if record.Plugin == nil || !record.Plugin.Snapshot().Phase.WasDispatched() {
			return rawResult{err: operation.ErrOutcomeConflict}
		}
		start.Receipt = commandReceipt(e.Scope(ctx), publicKey, record)
	}
	events := func(yield func(protocol.PluginStreamEvent, error) bool) {
		if opened.Dispatched {
			defer e.store.TrackDispatch(key)()
		}
		var seq uint64
		stopped := false
		result, err := opened.Invoke(func(_ context.Context, chunk framevalue.JSON) error {
			if stopped || !yield(protocol.PluginStreamEvent{Chunk: &protocol.PluginChunk{Seq: strconv.FormatUint(seq, 10), Data: chunk.Bytes()}}, nil) {
				stopped = true
				return context.Canceled
			}
			seq++
			return nil
		})
		if stopped {
			return
		}
		value, err := pluginResult(in.InvocationTarget, result, err)
		reply := &protocol.PluginReply{Kind: string(call.Kind())}
		if start.Receipt != nil {
			reply.Decision, err = CommandDecision(*start.Receipt, value, err)
			if err != nil {
				yield(protocol.PluginStreamEvent{}, err)
				return
			}
		} else if err == nil {
			reply.Value = value
		} else {
			problem := projectError(err).Problem()
			reply.Failure = &problem
		}
		yield(protocol.PluginStreamEvent{Result: reply}, nil)
	}
	return rawResult{value: start, events: eraseEventType(events)}
}

func invokeUnaryPlugin(opened plugins.OpenedCall, target protocol.InvocationTarget) rawResult {
	result, err := opened.Invoke(nil)
	output, err := pluginResult(target, result, err)
	return rawResult{value: output, err: err}
}

// Keep cancellation attached through admission. Once the original dispatch
// is durable, its lifetime belongs to Runtime, independently of HTTP delivery.
func (e *Endpoint) invokePluginCommand(ctx context.Context, call plugins.Call, target protocol.InvocationTarget, wait time.Duration) rawResult {
	parent, cancel := context.WithCancel(context.WithoutCancel(ctx))
	work, release, err := e.invocations.attach(parent)
	if err != nil {
		cancel()
		return rawResult{err: err}
	}
	finish := func() { release(); cancel() }
	stop := context.AfterFunc(ctx, cancel)
	opened, err := call.Open(work)
	if err != nil {
		stop()
		finish()
		return rawResult{err: wirePluginError(err)}
	}
	if !opened.Dispatched {
		defer stop()
		defer finish()
		return invokeUnaryPlugin(opened, target)
	}
	stop()
	finished := e.store.TrackDispatch(operation.OriginatingCommand(ctx).PluginKey)
	result := make(chan rawResult, 1)
	go func() {
		defer finish()
		defer finished()
		result <- invokeUnaryPlugin(opened, target)
	}()
	if value, completed := awaitDispatch(ctx, wait, result); completed {
		return value
	}
	return rawResult{err: protocol.ErrCommandProcessing}
}

func (s *Handler) commitInvalidation(ctx context.Context, in protocol.InvalidateContributionRequest, outcome atomicOutcome) error {
	source, err := parseContributionSource(in.Source)
	if err != nil {
		return err
	}
	err = s.pluginCalls.Invalidate(ctx, source, outcome.acknowledgement())
	if errors.Is(err, plugin.ErrStale) {
		return protocol.ErrBindingStale
	}
	return wirePluginError(err)
}

func (s *Handler) authorizePluginTarget(ctx context.Context, target framecall.Target) error {
	if target.Scope == extension.ScopeCall || target.Validate() != nil {
		return protocol.ErrTargetInvalid
	}
	if target.Scope == extension.ScopeSession {
		if binding, ok := operation.ComponentFrom(ctx); ok && binding.Effective.SessionID != "" && target.Reference != binding.Effective.SessionID {
			return protocol.ErrTargetInvalid
		}
		session, err := sessionParameter(target.Reference)
		if err != nil {
			return protocol.ErrTargetInvalid
		}
		if _, err := s.sessions.Info(ctx, session); err != nil {
			if errors.Is(wireSessionErr(err), protocol.ErrNotFound) {
				return protocol.ErrTargetInvalid
			}
			return wireSessionErr(err)
		}
	}
	return nil
}

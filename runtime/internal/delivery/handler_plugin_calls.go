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
	Receipt(context.Context, plugin.CommandRecord) (plugins.CommandReceipt, error)
	RetireCommand(context.Context, string, operation.Reply[struct{}]) error
	Invalidate(context.Context, plugin.ContributionSource, operation.Reply[struct{}]) error
	Prepare(context.Context, plugins.CallRequest, plugins.Delivery) (plugins.Call, error)
	Replay(plugin.CommandRecord) plugins.Call
}

func (h *handler) GetPluginContract(ctx context.Context, in protocol.GetPluginContractRequest) (*protocol.ContractDoc, error) {
	source, err := parseContributionSource(in.Source)
	if err != nil {
		return nil, err
	}
	contract, err := h.Plugins.Contract(ctx, source)
	if err != nil {
		return nil, wireBindingError(err, protocol.ErrContractInvalid)
	}
	reason := ""
	if !allowsProfessionalCalls(ctx) || !componentAllowsSource(ctx, in.Source) {
		reason = protocol.ErrAudienceForbidden.Code()
	} else if err := h.Plugins.CheckActive(ctx, source); err != nil {
		switch {
		case errors.Is(err, plugin.ErrNotFound), errors.Is(err, plugin.ErrStale):
			reason = protocol.ErrSourceChanged.Code()
		case errors.Is(err, plugin.ErrUnavailable):
			reason = protocol.ErrPluginUnavailable.Code()
		default:
			return nil, err
		}
	}
	doc := &protocol.ContractDoc{Source: in.Source}
	for _, method := range contract.Methods() {
		descriptor := method.Descriptor()
		op, err := describePluginOperation(h.pluginMethod(contract, method), in.Source, method, reason)
		if err != nil {
			return nil, err
		}
		doc.Signatures = append(doc.Signatures, protocol.Signature{Source: in.Source, Operation: op, Input: descriptor.Input, Output: descriptor.Output, Chunk: descriptor.Stream})
	}
	body, err := json.Marshal(doc.Signatures)
	if err != nil {
		return nil, err
	}
	if len(body) > MaxRPCBodyBytes/2 {
		content, err := h.publishContent(ctx, protocol.SessionKey{}, protocol.ContentContract, "signatures.json", "application/json", body)
		if err != nil {
			return nil, err
		}
		content.Source = &in.Source
		doc.Content = &content
		doc.Signatures = nil
	}
	return doc, nil
}

func (h *handler) pluginMethod(contract *plugincontract.Capability, method frame.Method) protocol.PluginMethod {
	op := protocol.PluginMethod{
		Name: method.Name(), Kind: pluginMethodKinds.mustWire(method.Kind()), Target: method.Target(),
		Audience: pluginAudiences.mustWire(h.PluginCalls.Audience(contract.Config().Reference, method)),
		Delivery: protocol.PluginDeliverySingle, Resume: protocol.PluginResumeNone,
	}
	if method.Streaming() {
		op.Delivery = protocol.PluginDeliveryStream
	}
	if contract.SnapshotStream(method.Name()) {
		op.Resume = protocol.PluginResumeSnapshot
	}
	return op
}

func describePluginOperation(declaration protocol.PluginMethod, source protocol.Source, method frame.Method, reason string) (protocol.PluginOperation, error) {
	op := protocol.PluginOperation{PluginMethod: declaration}
	if declaration.Audience == protocol.PluginAudienceHost {
		reason = protocol.ErrAudienceForbidden.Code()
	}
	if reason != "" {
		op.Budget = protocol.OperationBudget{Availability: protocol.BudgetUnavailable, Reason: reason}
		return op, nil
	}
	budget, err := pluginBudget(source, method)
	if err != nil {
		return op, err
	}
	op.Budget = budget
	op.Callable = budget.Availability != protocol.BudgetUnavailable
	return op, nil
}

func (h *handler) resolvePlugin(ctx context.Context, meta MethodMeta, in protocol.CallPluginRequest, recorded *plugin.Command) (*Method, error) {
	delivery := plugins.Unary
	if meta.Kind() == KindStream {
		delivery = plugins.Streaming
	}
	call, err := h.preparePlugin(ctx, in, delivery, recorded)
	if err != nil {
		return nil, err
	}
	switch call.Kind() {
	case frame.Query:
		meta.handling = queryMethod
	case frame.Command:
		meta.handling = pluginCommand
	default:
		return nil, protocol.ErrContractInvalid
	}
	return &Method{Meta: meta, plugin: call}, nil
}

func (h *handler) preparePlugin(ctx context.Context, in protocol.CallPluginRequest, delivery plugins.Delivery, recorded *plugin.Command) (plugins.Call, error) {
	if recorded != nil {
		// The release that accepted the command may be gone.
		return h.PluginCalls.Replay(recorded.Snapshot()), nil
	}
	source, err := parseContributionSource(in.Source)
	if err != nil {
		return nil, err
	}
	contract, err := h.Plugins.Contract(ctx, source)
	if err != nil {
		return nil, wirePluginError(err)
	}
	method, ok := contract.Method(in.Operation)
	if !ok {
		return nil, protocol.ErrOperationUnknown
	}
	if h.PluginCalls.Audience(contract.Config().Reference, method) == plugins.Professional {
		budget, err := pluginBudget(in.Source, method)
		if err != nil {
			return nil, err
		}
		if len(in.Input) > budget.RequestBytes || budget.Availability == protocol.BudgetUnavailable {
			return nil, protocol.ErrOperationLimited
		}
	}
	input, err := framevalue.ParseJSON(in.Input)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	request := plugins.CallRequest{Installation: source.Installation, Digest: source.Release, Contribution: source.Contribution, Contract: contract, Method: in.Operation, Target: in.Target, Input: input}
	call, err := h.PluginCalls.Prepare(ctx, request, delivery)
	if err != nil {
		return nil, wirePluginError(err)
	}
	if err := h.authorizePluginTarget(ctx, in.Target); err != nil {
		return nil, err
	}
	return call, nil
}

func pluginResult(target protocol.InvocationTarget, result framevalue.JSON, err error) (*protocol.PluginOutput, error) {
	refusal, refused := frame.RefusalOf(err)
	switch {
	case err == nil:
		return &protocol.PluginOutput{Output: result.Bytes()}, nil
	case refused:
		return nil, protocol.ProviderRefusal(protocol.PluginFailure{Source: target.Source, Operation: target.Operation, PluginCallFailure: protocol.PluginCallFailure{Code: refusal.Code, Message: refusal.Message}})
	case plugin.OutcomeLost(err):
		return nil, protocol.WithRegistration(protocol.NewFailure(protocol.ErrOutcomeUnknown, err.Error(), err), true)
	default:
		return nil, wirePluginError(err)
	}
}

// wirePluginProviderError presents a failure that a plugin settled on while it served
// one of Runtime's own methods. Any other error stays as it is.
func wirePluginProviderError(err error, refused protocol.ProblemKind) error {
	if refusal, ok := frame.RefusalOf(err); ok {
		return protocol.NewFailure(refused, refusal.Message, err)
	}
	if plugin.OutcomeLost(err) {
		return protocol.NewFailure(protocol.ErrOutcomeUnknown, err.Error(), err)
	}
	return err
}

func (e *Endpoint) executePlugin(ctx context.Context, method *Method, in protocol.CallPluginRequest, publicKey string, wait time.Duration) rawResult {
	call := method.plugin
	if method.Meta.Kind() == kindUnary && call.Kind() == frame.Command {
		return e.invokePluginCommand(ctx, call, in.InvocationTarget, wait)
	}
	opened, err := call.Open(ctx)
	if err != nil {
		return rawResult{err: wirePluginError(err)}
	}
	if method.Meta.Kind() == kindUnary {
		return invokeUnaryPlugin(opened, in.InvocationTarget)
	}
	start := &protocol.PluginStart{InvocationTarget: in.InvocationTarget}
	var receipt *protocol.Receipt
	if call.Kind() == frame.Command {
		record, err := e.idempotency.CommittedEvidence(ctx, operation.OriginatingCommand(ctx).PluginKey)
		if err != nil {
			return rawResult{err: err}
		}
		if record.Plugin == nil || record.Retired() {
			return rawResult{err: operation.ErrOutcomeConflict}
		}
		receipt = commandReceipt(e.Scope(ctx), publicKey, record)
		start.Receipt = new(receipt.Clone())
	}
	events := func(yield func(protocol.PluginStreamEvent, error) bool) {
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
		reply := &protocol.PluginReply{Kind: pluginMethodKinds.mustWire(call.Kind())}
		if receipt != nil {
			reply.Decision, err = CommandDecision(*receipt, value, err)
			if err != nil {
				yield(protocol.PluginStreamEvent{}, err)
				return
			}
		} else if err == nil {
			reply.Value = value
		} else {
			problem := toFailure(err).Problem()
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
	if sending := e.target.Store.ActiveDispatch(operation.Identity(ctx)); sending != nil {
		if _, sent := awaitDispatch(ctx, wait, sending); !sent {
			return rawResult{err: protocol.ErrCommandProcessing}
		}
	}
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
	result := make(chan rawResult, 1)
	go func() {
		defer finish()
		result <- invokeUnaryPlugin(opened, target)
	}()
	if value, completed := awaitDispatch(ctx, wait, result); completed {
		return value
	}
	return rawResult{err: protocol.ErrCommandProcessing}
}

func (h *handler) commitInvalidation(ctx context.Context, in protocol.InvalidateContributionRequest, outcome atomicOutcome) error {
	source, err := parseContributionSource(in.Source)
	if err != nil {
		return err
	}
	err = h.PluginCalls.Invalidate(ctx, source, outcome.acknowledgement())
	if errors.Is(err, plugin.ErrStale) {
		return protocol.ErrBindingStale
	}
	return wirePluginError(err)
}

func (h *handler) authorizePluginTarget(ctx context.Context, target framecall.Target) error {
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
		if _, err := h.Sessions.Info(ctx, session); err != nil {
			if errors.Is(wireSessionError(err), protocol.ErrNotFound) {
				return protocol.ErrTargetInvalid
			}
			return wireSessionError(err)
		}
	}
	return nil
}

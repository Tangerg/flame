package delivery

import (
	"context"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/frame/sdk/go/process"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type pluginCallUseCases interface {
	RenderSessionMarkdown(context.Context, identity.SessionID, []byte) (string, error)
	Command(context.Context, string) (*plugin.Command, error)
	RetireCommand(context.Context, string, operation.Reply[struct{}]) error
	NotifyChange(context.Context, plugin.ContributionID) error
	Prepare(context.Context, plugins.CallRequest, plugins.Delivery) (plugins.Call, error)
	ResolvePoint(context.Context, *plugincontract.Point, plugincontract.PointContext, []plugins.PointReference) ([]plugins.PointBinding, error)
}

func (s *Handler) GetPluginCommand(ctx context.Context, in protocol.PluginCommandRequest) (*protocol.CallPluginRequest, error) {
	if in.Namespace != s.scope {
		return nil, protocol.ErrIdempotencyStoreMismatch
	}
	identity := operation.Identity(operation.Bind(ctx, s.scope, operation.ScopedKey(ctx, in.Key)))
	command, err := s.pluginCalls.Command(ctx, identity)
	if err != nil {
		return nil, wirePluginError(err)
	}
	record := command.Snapshot()
	return &protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: record.Provider.InstallationID.String(), Digest: record.Provider.Digest.String(),
			Contribution: record.Contribution.String(), Contract: record.Contract.String(),
			Method: record.Method, Target: record.Invocation.Target,
		},
		Input: record.Input.String(),
	}, nil
}

func (s *Handler) ResolvePluginPoint(ctx context.Context, in protocol.ResolvePluginPointRequest) (*protocol.List[protocol.PluginPointBinding], error) {
	contract, err := plugincontract.ParsePoint([]byte(in.Contract))
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	order := make([]plugins.PointReference, 0, len(in.Order))
	for _, value := range in.Order {
		installation, err := identity.ParseInstallation(value.InstallationID)
		if err != nil {
			return nil, protocol.InvalidParameters(err)
		}
		contribution, err := plugin.ParseContributionID(value.Contribution)
		if err != nil {
			return nil, protocol.InvalidParameters(err)
		}
		order = append(order, plugins.PointReference{Installation: installation, Contribution: contribution})
	}
	values, err := s.pluginCalls.ResolvePoint(ctx, contract, plugincontract.PointContext{Target: in.Target, Attributes: []byte(in.Attributes)}, order)
	if err != nil {
		return nil, wirePluginError(err)
	}
	result := make([]protocol.PluginPointBinding, 0, len(values))
	for _, value := range values {
		result = append(result, protocol.PluginPointBinding{InstallationID: value.Reference.Installation.String(), Digest: value.Digest.String(), Contribution: value.Reference.Contribution.String(), Value: value.Value.String()})
	}
	return protocol.NewList(result), nil
}

func (s *Handler) GetPluginContract(ctx context.Context, in protocol.GetPluginContractRequest) (*protocol.ContractDoc, error) {
	source, err := parseContributionSource(in.Source)
	if err != nil {
		return nil, err
	}
	contract, err := s.plugins.Contract(ctx, source)
	if err != nil {
		return nil, wirePluginError(err)
	}
	doc := &protocol.ContractDoc{Source: in.Source}
	for _, method := range contract.Methods() {
		descriptor := method.Descriptor()
		op := describePluginOperation(source.Contract, method)
		doc.Signatures = append(doc.Signatures, protocol.Signature{Source: in.Source, Operation: op, Input: descriptor.Input, Output: descriptor.Output, Chunk: descriptor.Stream})
	}
	return doc, nil
}

func describePluginOperation(reference string, method frame.Method) protocol.PluginOperation {
	op := protocol.PluginOperation{Name: method.Name(), Kind: string(method.Kind()), Target: method.Target(), Delivery: "single", Resume: "none"}
	if method.Streaming() {
		op.Delivery = "stream"
	}
	if plugins.HostOperation(reference, method) {
		op.Audience = "host"
		op.Budget = protocol.OperationBudget{Availability: "unavailable", Reason: "audience_forbidden"}
		return op
	}
	op.Audience = "professional"
	op.Callable = true
	// Limits apply to complete encoded envelopes, including credentials,
	// command receipts and the Frame transport's own framing bytes.
	frameLimit := process.MaxFrameBytes()
	op.Budget = protocol.OperationBudget{Availability: "restricted", RequestBytes: min(frameLimit, MaxRPCBodyBytes), ResponseBytes: frameLimit, FrameBytes: frameLimit, Reason: "encoded_envelope"}
	return op
}

func (s *Handler) PreparePluginCall(ctx context.Context, in protocol.CallPluginRequest) (frame.MethodKind, func(context.Context) (*protocol.CallPluginResponse, error), error) {
	request, err := parsePluginCall(in)
	if err != nil {
		return "", nil, err
	}
	call, err := s.pluginCalls.Prepare(ctx, request, plugins.Unary)
	if err != nil {
		return "", nil, wirePluginError(err)
	}
	return call.Kind(), func(ctx context.Context) (*protocol.CallPluginResponse, error) {
		return invokePlugin(ctx, call, nil)
	}, nil
}

func invokePlugin(ctx context.Context, call plugins.Call, send frame.Send[framevalue.JSON]) (*protocol.CallPluginResponse, error) {
	output, err := call.Invoke(ctx, send)
	if failure, known := frame.RefusalOf(err); known {
		return &protocol.CallPluginResponse{Failure: &protocol.PluginCallFailure{Code: failure.Code, Message: failure.Message}}, nil
	}
	if err != nil {
		return nil, wirePluginError(err)
	}
	return &protocol.CallPluginResponse{Output: output.String()}, nil
}

func parsePluginCall(in protocol.CallPluginRequest) (plugins.CallRequest, error) {
	route := in.Route
	id, digest, err := parseInstallationRelease(route.InstallationID, route.Digest)
	if err != nil {
		return plugins.CallRequest{}, err
	}
	contribution, err := plugin.ParseContributionID(route.Contribution)
	if err != nil {
		return plugins.CallRequest{}, protocol.InvalidParameters(err)
	}
	contract, err := plugincontract.ParseCapability([]byte(route.Contract))
	if err != nil {
		return plugins.CallRequest{}, protocol.InvalidParameters(err)
	}
	input, err := framevalue.ParseJSON([]byte(in.Input))
	if err != nil {
		return plugins.CallRequest{}, protocol.InvalidParameters(err)
	}
	return plugins.CallRequest{Installation: id, Digest: digest, Contribution: contribution, Contract: contract, Method: route.Method, Input: input, Target: route.Target}, nil
}

func (s *Handler) PreparePluginStream(ctx context.Context, in protocol.CallPluginRequest) (frame.MethodKind, func(context.Context) (struct{}, iter.Seq2[protocol.PluginStreamEvent, error], error), error) {
	request, err := parsePluginCall(in)
	if err != nil {
		return "", nil, err
	}
	call, err := s.pluginCalls.Prepare(ctx, request, plugins.Streaming)
	if err != nil {
		return "", nil, wirePluginError(err)
	}
	return call.Kind(), func(ctx context.Context) (struct{}, iter.Seq2[protocol.PluginStreamEvent, error], error) {
		return struct{}{}, func(yield func(protocol.PluginStreamEvent, error) bool) {
			stopped := false
			response, err := invokePlugin(ctx, call, func(_ context.Context, chunk framevalue.JSON) error {
				if stopped || !yield(protocol.PluginStreamEvent{Kind: protocol.PluginStreamChunk, Value: chunk.String()}, nil) {
					stopped = true
					return context.Canceled
				}
				return nil
			})
			if stopped {
				return
			}
			switch {
			case err != nil:
				yield(protocol.PluginStreamEvent{}, err)
			case response.Failure != nil:
				yield(protocol.PluginStreamEvent{Kind: protocol.PluginStreamFailure, Failure: response.Failure}, nil)
			default:
				yield(protocol.PluginStreamEvent{Kind: protocol.PluginStreamResult, Value: response.Output}, nil)
			}
		}, nil
	}, nil
}

func (s *Handler) NotifyPluginChange(ctx context.Context, notice protocol.PluginChangeNotice) error {
	contribution, err := plugin.ParseContributionID(notice.Contribution)
	if err != nil {
		return protocol.InvalidParameters(err)
	}
	return wirePluginError(s.pluginCalls.NotifyChange(ctx, contribution))
}

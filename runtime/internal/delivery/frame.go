package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// InvokeFrame serves one operation of the Runtime capability a plugin backend
// imports. A command's Frame identity is its idempotency key when the operation
// replays; every protocol failure is a definite refusal named by its problem
// type, as it is a definite response over HTTP.
func (e *Endpoint) InvokeFrame(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
	name := Name(invocation.Member())
	method, found := contract.lookup(name)
	if !found || method.Meta.Operation == OperationExtension || (emit != nil) != (method.Meta.Kind == KindStream) {
		return framevalue.JSON{}, frame.ErrContractMismatch
	}
	parameters, meta, err := protocol.SplitRequestMeta(invocation.Input().Bytes())
	if err != nil {
		return framevalue.JSON{}, refusal(protocol.ProjectError(err))
	}
	options := protocol.CallMetadata{RequestMeta: meta}
	if invocation.Kind() == frame.Command && method.Meta.Idempotency.Replays() {
		options.IdempotencyKey = invocation.CommandID()
	}
	result := e.InvokeWire(ctx, name, parameters, options)
	if result.Failure != nil {
		return framevalue.JSON{}, refusal(result.Failure)
	}
	if emit == nil {
		return framevalue.EncodeJSON(result.Value)
	}
	if err := emitPart(ctx, emit, protocol.RuntimeStreamPart[any, any]{Acknowledgement: &result.Value}); err != nil {
		return framevalue.JSON{}, err
	}
	for event, err := range result.Events {
		if err != nil {
			return framevalue.JSON{}, err
		}
		if err := emitPart(ctx, emit, protocol.RuntimeStreamPart[any, any]{Event: &event}); err != nil {
			return framevalue.JSON{}, err
		}
	}
	return framevalue.EncodeJSON(struct{}{})
}

func emitPart(ctx context.Context, emit frame.Send[framevalue.JSON], part protocol.RuntimeStreamPart[any, any]) error {
	encoded, err := framevalue.EncodeJSON(part)
	if err != nil {
		return err
	}
	return emit(ctx, encoded)
}

func refusal(failure protocol.Failure) error {
	problem := failure.Problem()
	refused := &frame.Refusal{Code: problem.Type, Message: problem.Detail}
	if err := refused.Validate(); err != nil {
		return errors.Join(failure, err)
	}
	return refused
}

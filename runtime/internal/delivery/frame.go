package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// InvokeFrame serves every Runtime import through the same endpoint. A
// command's Frame identity is its idempotency key when the operation replays.
// A refusal can direct the caller to look up an earlier effect. Only an
// unknown disposition of this command makes its own outcome uncertain.
func (e *Endpoint) InvokeFrame(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
	name := Name(invocation.Member())
	method, found := contract.lookup(name)
	if !found || method.Meta.Operation == OperationExtension || (emit != nil) != (method.Meta.Kind == KindStream) {
		return framevalue.JSON{}, frame.ErrContractMismatch
	}
	parameters, options, err := protocol.SplitRequest(invocation.Input().Bytes())
	if err != nil {
		return framevalue.JSON{}, refusal(protocol.ProjectError(err))
	}
	if options.IdempotencyKey != "" {
		return framevalue.JSON{}, frame.ErrContractMismatch
	}
	if invocation.Kind() == frame.Command && method.Meta.Idempotency.Replays() {
		options.IdempotencyKey = invocation.CommandID()
	}
	result := e.InvokeWire(ctx, name, parameters, options)
	if result.Failure != nil {
		problem := result.Failure.Problem()
		if invocation.Kind() == frame.Command && problem.Recovery == protocol.RecoverLookup && problem.Recorded == nil {
			return framevalue.JSON{}, frame.ErrOutcomeUnknown
		}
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
	refused := &frame.Refusal{Code: problem.Code, Message: problem.Message}
	if err := refused.Validate(); err != nil {
		return errors.Join(failure, err)
	}
	return refused
}

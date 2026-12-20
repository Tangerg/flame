package dispatch

import (
	"context"
	"errors"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
)

type Router struct {
	endpoint *delivery.Endpoint
}

func New(endpoint *delivery.Endpoint) (*Router, error) {
	if endpoint == nil {
		return nil, errors.New("dispatch: delivery endpoint is required")
	}
	return &Router{endpoint: endpoint}, nil
}

type Reply struct {
	Response    jsonrpc.Response
	EventStream iter.Seq[StreamFrame]
}

func (r *Router) Call(ctx context.Context, request *jsonrpc.Request) Reply {
	parameters, options, err := protocol.SplitRequest(request.Params)
	if err != nil {
		return errorReply(request.ID, errorToRPC(err))
	}
	name := delivery.Name(request.Method)
	return adaptResult(request.ID, r.endpoint.InvokeWire(ctx, name, parameters, options))
}

func adaptResult(id jsonrpc.ID, result protocol.OperationResult) Reply {
	if result.Failure != nil {
		return errorReply(id, errorToRPC(result.Failure))
	}
	response, err := protocol.NewRPCResult(id, result.Value)
	if err != nil {
		return errorReply(id, problemError(protocol.ErrInternalError, "the runtime could not encode the response"))
	}
	if result.Receipt != nil {
		decision := protocol.CommandDecision{State: "done", Receipt: *result.Receipt, Value: response.Result}
		if reply, ok := result.Value.(*protocol.CallPluginResponse); ok && reply.Failure != nil {
			if decision.Receipt.Source == nil || decision.Receipt.Operation == "" {
				return errorReply(id, problemError(protocol.ErrInternalError, "missing provider identity for a command refusal"))
			}
			decision.State = "failed"
			decision.Value = nil
			decision.Failure = &protocol.FailureData{
				Code: protocol.PluginRefused, Message: "the original provider refused the command", Recovery: protocol.RecoverReview,
				Plugin: &protocol.PluginFailure{Source: *decision.Receipt.Source, Operation: decision.Receipt.Operation, PluginCallFailure: *reply.Failure},
			}
		}
		response, err = protocol.NewRPCResult(id, decision)
		if err != nil {
			return errorReply(id, problemError(protocol.ErrInternalError, "the runtime could not encode the command decision"))
		}
	}
	reply := Reply{Response: *response}
	if result.Events != nil {
		reply.EventStream = adaptOperationEvents(result.Events)
	}
	return reply
}

func errorReply(id jsonrpc.ID, failure *jsonrpc.Error) Reply {
	return Reply{Response: *protocol.NewRPCErrorResponse(id, failure)}
}

// Close on a missing frame so the client can detect a discontinuity.
func adaptOperationEvents(events iter.Seq2[any, error]) iter.Seq[StreamFrame] {
	return func(yield func(StreamFrame) bool) {
		for event, err := range events {
			if err != nil {
				return
			}
			frame, publishable := frameOperationEvent(event)
			if !publishable || !yield(frame) {
				return
			}
		}
	}
}

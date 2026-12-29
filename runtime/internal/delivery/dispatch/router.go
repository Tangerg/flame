package dispatch

import (
	"context"
	"errors"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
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
	EventStream iter.Seq[jsonrpc.Message]
}

func (r *Router) Call(ctx context.Context, request *jsonrpc.Request) Reply {
	requestID := operation.RequestID(ctx)
	parameters, options, err := protocol.SplitRequest(request.Params)
	if err != nil {
		return errorReply(request.ID, Error(requestID, protocol.WithRegistration(protocol.ProjectError(err), false)))
	}
	name := delivery.Name(request.Method)
	return adaptResult(requestID, request.ID, request.Method, r.endpoint.InvokeWire(ctx, name, parameters, options))
}

func adaptResult(requestID string, id jsonrpc.ID, method string, result protocol.OperationResult) Reply {
	var value any = result.Value
	if receipt := result.Receipt; receipt != nil {
		decision, err := delivery.CommandDecision(*receipt, result.Value, result.Failure)
		if err != nil {
			return errorReply(id, Error(requestID, err))
		}
		value = decision
	} else if result.Failure != nil {
		return errorReply(id, Error(requestID, result.Failure))
	}
	response, err := protocol.NewRPCResult(id, value)
	if err != nil {
		return errorReply(id, Error(requestID, protocol.ErrInternal))
	}
	reply := Reply{Response: *response}
	if result.Events != nil {
		reply.EventStream = adaptOperationEvents(requestID, protocol.StreamEventMethod(method), result.Events)
	}
	return reply
}

func errorReply(id jsonrpc.ID, failure *jsonrpc.Error) Reply {
	return Reply{Response: *protocol.NewRPCErrorResponse(id, failure)}
}

func adaptOperationEvents(requestID, method string, events iter.Seq2[any, error]) iter.Seq[jsonrpc.Message] {
	return func(yield func(jsonrpc.Message) bool) {
		for event, err := range events {
			if err == nil {
				if notification, encodeErr := protocol.NewRPCNotification(method, event); encodeErr == nil {
					if !yield(notification) {
						return
					}
					continue
				}
				err = protocol.ErrInternal
			}
			failure, ok := errors.AsType[*protocol.StreamError](err)
			if !ok {
				failure = protocol.NewStreamError(protocol.ProjectError(err), requestID, false)
			}
			notification, err := protocol.NewRPCNotification(protocol.StreamErrorMethod, failure)
			if err == nil {
				yield(notification)
			}
			return
		}
	}
}

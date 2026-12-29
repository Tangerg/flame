package client

import (
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type frameBinding struct {
	method  frame.Method
	service frame.Service
}

// NewFrame reaches Runtime through a backend's host imports. A caller's
// scope is a precondition on the host binding, never a routing instruction.
func NewFrame(services map[string]frame.Service) (*Client, error) {
	imports, err := protocol.RuntimeCapabilities()
	if err != nil {
		return nil, err
	}
	if len(services) != len(imports) {
		return nil, fmt.Errorf("runtime: expected %d host imports, got %d", len(imports), len(services))
	}
	bindings := make(map[string]frameBinding)
	for slot, capability := range imports {
		service := services[slot]
		if !service.Implements(capability) {
			return nil, fmt.Errorf("runtime: missing or mismatched host import %q", slot)
		}
		for _, method := range capability.Methods() {
			bindings[method.Name()] = frameBinding{method: method, service: service}
		}
	}
	return &Client{runtime: bindings, calls: make(map[*remoteCall]struct{})}, nil
}

func (c *Client) invokeFrame(ctx context.Context, meta methodMeta, name string, parameters any, options protocol.CommandOptions, operation operation) (protocol.OperationResult, error) {
	binding, found := c.runtime[name]
	if !found {
		return protocol.OperationResult{}, protocol.NewFailure(protocol.ErrMethodNotFound, "runtime operation is not available to plugins")
	}
	if options.WaitMs != nil {
		return protocol.OperationResult{}, protocol.NewFailure(protocol.ErrInvalidParams, "Frame host calls use the native invocation lifetime")
	}
	encoded, err := protocol.JoinRequest(parameters, protocol.CommandOptions{})
	if err != nil {
		return protocol.OperationResult{}, protocol.InvalidParameters(err)
	}
	input, err := framevalue.ParseJSON(encoded)
	if err != nil {
		return protocol.OperationResult{}, protocol.InvalidParameters(err)
	}
	var invocation frame.Invocation
	if binding.method.Kind() == frame.Command {
		id := options.IdempotencyKey
		if id == "" {
			if meta.ReturnsDecision {
				return protocol.OperationResult{}, protocol.NewFailure(protocol.ErrInvalidParams, "a durable command requires an idempotency key")
			}
			id = rand.Text()
		}
		invocation, err = frame.NewCommandInvocation(id, name, input)
	} else {
		invocation, err = frame.NewQueryInvocation(name, input)
	}
	if err != nil {
		return protocol.OperationResult{}, protocol.InvalidParameters(err)
	}
	call, err := c.begin(ctx)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	if !binding.method.Streaming() {
		defer call.finish(nil)
		reply, err := binding.service.Invoke(call.ctx, invocation)
		if err != nil {
			return protocol.OperationResult{}, frameFailure(err, operation)
		}
		value, err := meta.decodeResult(reply.Bytes(), parameters)
		if err != nil {
			if operation == commandOperation {
				err = commandDeliveryError(err)
			}
			return protocol.OperationResult{}, err
		}
		return protocol.OperationResult{Value: value}, nil
	}
	return streamFrame(call, meta, binding.service, invocation, parameters, operation)
}

func streamFrame(call *remoteCall, meta methodMeta, service frame.Service, invocation frame.Invocation, parameters any, operation operation) (protocol.OperationResult, error) {
	parts := make(chan any)
	var terminal error

	// The service owns completion even if the caller never reads an event.
	// Closing parts publishes its final error without waiting for a receiver.
	go func() {
		defer close(parts)
		defer call.finish(nil)
		acknowledged := false
		_, err := service.Stream(call.ctx, invocation, func(ctx context.Context, chunk framevalue.JSON) error {
			var part protocol.RuntimeStreamPart[jsontext.Value, jsontext.Value]
			if err := chunk.Decode(&part); err != nil {
				return err
			}
			var value any
			if !acknowledged {
				if part.Acknowledgement == nil || part.Event != nil {
					return invalidRemote("stream must begin with its acknowledgement")
				}
				ack, err := meta.decodeResult(part.Acknowledgement, parameters)
				if err != nil {
					return err
				}
				value = ack
				acknowledged = true
			} else {
				if part.Event == nil || part.Acknowledgement != nil {
					return invalidRemote("stream acknowledgement must be followed by events")
				}
				event := reflect.New(meta.Event)
				if err := protocol.DecodeResponse(part.Event, event.Interface()); err != nil {
					return err
				}
				value = event.Elem().Interface()
			}
			select {
			case parts <- value:
				return nil
			case <-ctx.Done():
				return frame.ContextError(ctx)
			}
		})
		if cause := call.contextError(); cause != nil {
			terminal = cause
		} else if err != nil {
			terminal = frameFailure(err, operation)
		} else if !acknowledged {
			terminal = invalidRemote("stream ended without its acknowledgement")
		}
	}()
	ack, ok := <-parts
	if !ok {
		return protocol.OperationResult{}, terminal
	}
	return protocol.OperationResult{Value: ack, Events: func(yield func(any, error) bool) {
		defer func() {
			call.cancel(nil)
			<-call.done
		}()
		for event := range parts {
			if !yield(event, nil) {
				return
			}
		}
		if terminal != nil {
			yield(nil, terminal)
		}
	}}, nil
}

func frameFailure(err error, operation operation) error {
	if refusal, refused := frame.RefusalOf(err); refused {
		if failure, decodeErr := protocol.DecodeProblem(refusal.Code, refusal.Message); decodeErr == nil {
			return failure
		}
		return refusal
	}
	if operation == commandOperation && errors.Is(err, frame.ErrOutcomeUnknown) {
		return fmt.Errorf("%w: %w", ErrAcknowledgementUnknown, err)
	}
	return err
}

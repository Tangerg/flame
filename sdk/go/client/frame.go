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

// NewFrame reaches Runtime through a plugin backend's host imports. The host
// owns the idempotency namespace and replay cursor of every call it carries, so
// a caller cannot choose them.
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
		if service == nil {
			return nil, fmt.Errorf("runtime: missing host import %q", slot)
		}
		for _, method := range capability.Methods() {
			bindings[method.Name()] = frameBinding{method: method, service: service}
		}
	}
	return &Client{runtime: bindings, calls: make(map[*remoteCall]struct{})}, nil
}

func (r *Client) invokeFrame(ctx context.Context, meta methodMeta, name string, parameters any, options protocol.CallMetadata, operation operation) (protocol.OperationResult, error) {
	if options.IdempotencyNamespace != "" || options.AfterEventID != "" {
		return protocol.OperationResult{}, protocol.InvalidParameters(errors.New("runtime: the host owns the namespace and replay cursor of a plugin's calls"))
	}
	binding, found := r.runtime[name]
	if !found {
		return protocol.OperationResult{}, protocol.NewFailure(protocol.ErrMethodNotFound, "runtime operation is not available to plugins")
	}
	encoded, err := protocol.JoinRequestMeta(parameters, options.RequestMeta)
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
			id = rand.Text()
		}
		invocation, err = frame.NewCommandInvocation(id, name, input)
	} else {
		invocation, err = frame.NewQueryInvocation(name, input)
	}
	if err != nil {
		return protocol.OperationResult{}, protocol.InvalidParameters(err)
	}
	call, err := r.begin(ctx)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	if !binding.method.Streaming() {
		defer call.finish(nil)
		reply, err := binding.service.Invoke(call.ctx, invocation)
		if err != nil {
			return protocol.OperationResult{}, frameFailure(err, operation)
		}
		value, err := meta.decodeResult(reply.Bytes())
		if err != nil {
			return protocol.OperationResult{}, errors.Join(frame.ErrOutcomeUnknown, err)
		}
		return protocol.OperationResult{Value: value}, nil
	}
	streaming, ok := binding.service.(frame.StreamingService)
	if !ok {
		call.finish(nil)
		return protocol.OperationResult{}, frame.ErrContractMismatch
	}
	return streamFrame(call, meta, streaming, invocation, operation)
}

type streamPart struct {
	Acknowledgement jsontext.Value `json:"acknowledgement,omitzero"`
	Event           jsontext.Value `json:"event,omitzero"`
}

type framePart struct {
	value any
	err   error
}

func streamFrame(call *remoteCall, meta methodMeta, service frame.StreamingService, invocation frame.Invocation, operation operation) (protocol.OperationResult, error) {
	acknowledged := make(chan any, 1)
	parts := make(chan framePart)
	go func() {
		defer close(parts)
		var ack bool
		_, err := service.Stream(call.ctx, invocation, func(ctx context.Context, chunk framevalue.JSON) error {
			var part streamPart
			if err := chunk.Decode(&part); err != nil {
				return err
			}
			if !ack {
				if len(part.Acknowledgement) == 0 || len(part.Event) != 0 {
					return invalidRemote("stream must begin with its acknowledgement")
				}
				value, err := meta.decodeResult(part.Acknowledgement)
				if err != nil {
					return err
				}
				ack = true
				acknowledged <- value
				return nil
			}
			if len(part.Event) == 0 || len(part.Acknowledgement) != 0 {
				return invalidRemote("stream acknowledgement must be followed by events")
			}
			event := reflect.New(meta.Event)
			if err := protocol.DecodeResponse(part.Event, event.Interface()); err != nil {
				return err
			}
			select {
			case parts <- framePart{value: event.Elem().Interface()}:
				return nil
			case <-ctx.Done():
				return frame.ContextError(ctx)
			}
		})
		if err == nil && !ack {
			err = invalidRemote("stream ended without its acknowledgement")
		}
		if err == nil {
			return
		}
		failure := frameFailure(err, operation)
		if !ack {
			close(acknowledged)
			select {
			case parts <- framePart{err: failure}:
			case <-call.ctx.Done():
			}
			return
		}
		select {
		case parts <- framePart{err: failure}:
		case <-call.ctx.Done():
		}
	}()
	value, ok := <-acknowledged
	if !ok {
		failure := <-parts
		call.cancel(nil)
		for range parts {
		}
		call.finish(nil)
		return protocol.OperationResult{}, failure.err
	}
	return protocol.OperationResult{Value: value, Events: func(yield func(any, error) bool) {
		defer func() {
			call.cancel(nil)
			for range parts {
			}
			call.finish(nil)
		}()
		for part := range parts {
			if !yield(part.value, part.err) || part.err != nil {
				return
			}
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
		return errors.Join(ErrAcknowledgementUnknown, err)
	}
	return err
}

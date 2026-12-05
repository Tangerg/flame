package mcp

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"iter"
	"sync"
	"time"

	"github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	coremetadata "github.com/Tangerg/scope/core/metadata"
)

// A cooperative backend can settle its original outcome after a negative chunk
// acknowledgement. A peer that ignores it cannot hold the consumer indefinitely.

const streamStopGrace = 2 * time.Second

const StreamMetadataKey = "io.github.tangerg.flame/stream.v1"

type deliveredChunk struct {
	Sequence uint64         `json:"sequence"`
	Value    jsontext.Value `json:"value"`
}

func chunkDeliveryMethod() (*Method[deliveredChunk, bool], error) {
	return NewMethod[deliveredChunk, bool](frame.MethodConfig{Name: "flame.stream/deliver.v1", Kind: frame.Command, Target: "call", Description: "Deliver one ordered chunk to its captured stream consumer."})
}

func streamDeliveryContract() (frame.MethodDescriptor, error) {
	method, err := chunkDeliveryMethod()
	if err != nil {
		return frame.MethodDescriptor{}, err
	}
	return method.Descriptor(), nil
}

func (m *StreamingMethod[P, C, R]) RegisterServer(backend *Backend, handler func(context.Context, *sdk.ServerSession, Command[P]) iter.Seq2[StreamValue[C, R], error]) error {
	if m == nil || backend == nil || handler == nil {
		return errors.New("plugin: streaming backend and handler are required")
	}
	return backend.register(bindStreaming(m, handler))
}

func invokeBackendStream(ctx context.Context, session *sdk.ServerSession, method boundMethod, wire *invokeParams) (*methodResult[jsontext.Value], error) {
	var ref CallbackRef
	if err := json.Unmarshal(wire.Meta[StreamMetadataKey], &ref, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	if err := ref.Validate(); err != nil {
		return nil, err
	}
	sequence, err := method.stream(ctx, session, wire)
	if err != nil {
		return nil, err
	}
	delivery, err := chunkDeliveryMethod()
	if err != nil {
		return nil, err
	}
	var index uint64
	for value, err := range sequence {
		if err != nil {
			if refusal, known := errors.AsType[*framecall.Refusal](err); known {
				return &methodResult[jsontext.Value]{Failure: refusal}, nil
			}
			return nil, err
		}
		if value.Kind == streamResult {
			return &methodResult[jsontext.Value]{Value: new(value.Value)}, nil
		}
		if value.Kind != streamChunk || index == ^uint64(0) {
			return nil, errors.New("plugin: invalid backend stream ordering")
		}
		index++
		ack, err := CallHost(ctx, ref, delivery, NewCommandID(), deliveredChunk{Sequence: index, Value: value.Value})
		if err != nil {
			return nil, err
		}
		if !ack {
			return nil, errors.New("plugin: stream consumer did not acknowledge chunk")
		}
	}
	return nil, ErrStreamUnconfirmed
}

type pendingChunk struct {
	value        jsontext.Value
	acknowledged chan bool
}

func (chunk pendingChunk) acknowledge(ctx context.Context, consumed bool, invocationDone <-chan struct{}) bool {
	chunk.acknowledged <- consumed
	if consumed {
		return true
	}
	select {
	case <-invocationDone:
	case <-ctx.Done():
	case <-time.After(streamStopGrace):
	}
	return false
}

type streamCompletion struct {
	value jsontext.Value
	err   error
}

func (c streamCompletion) result(maximum int64) (jsontext.Value, error) {
	if c.err != nil {
		return nil, c.err
	}
	if c.value == nil {
		return nil, ErrStreamUnconfirmed
	}
	if int64(len(c.value)) > maximum {
		return nil, errors.New("plugin: stream final result exceeds response capacity")
	}
	return c.value, nil
}

func (b *Binding) streamReceiver(call context.Context, chunks chan<- pendingChunk, limits CallbackLimits) (Callback, error) {
	method, err := chunkDeliveryMethod()
	if err != nil {
		return Callback{}, err
	}
	var mu sync.Mutex
	var received uint64
	return NewCallback(method, nil, func(ctx context.Context, command Command[deliveredChunk]) (bool, error) {
		if !mu.TryLock() {
			return false, errors.New("plugin: concurrent stream chunk delivery refused")
		}
		defer mu.Unlock()
		if command.Input.Sequence != received+1 || received == ^uint64(0) {
			return false, errors.New("plugin: stream chunk is not the next original position")
		}
		if err := b.method.ValidateChunk(command.Input.Value); err != nil {
			return false, err
		}
		if int64(len(command.Input.Value)) > limits.MaxResponseBytes {
			return false, errors.New("plugin: stream chunk exceeds response capacity")
		}
		chunk := pendingChunk{value: append(jsontext.Value(nil), command.Input.Value...), acknowledged: make(chan bool, 1)}
		select {
		case chunks <- chunk:
		case <-ctx.Done():
			return false, context.Cause(ctx)
		case <-call.Done():
			return false, context.Cause(call)
		}
		select {
		case accepted := <-chunk.acknowledged:
			received++
			return accepted, nil
		case <-ctx.Done():
			return false, context.Cause(ctx)
		case <-call.Done():
			return false, context.Cause(call)
		}
	})
}

func (b *Binding) StreamWithMetadata(ctx context.Context, callbacks *Callbacks, limits CallbackLimits, id CommandID, input framevalue.JSON, metadata sdk.ParamsBase) iter.Seq2[StreamValue[jsontext.Value, jsontext.Value], error] {
	if b != nil {
		b = new(*b)
	}
	frozen := coremetadata.Map(metadata.Meta).Clone()
	_, metadataErr := json.Marshal(sdk.ParamsBase{Meta: sdk.Meta(frozen)})
	return func(yield func(StreamValue[jsontext.Value, jsontext.Value], error) bool) {
		fail := func(err error) {
			yield(StreamValue[jsontext.Value, jsontext.Value]{}, errors.Join(ErrStreamUnconfirmed, err, frame.ContextError(ctx)))
		}
		params, err := b.streamParams(ctx, callbacks, id, input, sdk.ParamsBase{Meta: sdk.Meta(frozen.Clone())})
		if err := errors.Join(err, metadataErr); err != nil {
			fail(err)
			return
		}
		call, cancel := context.WithCancel(ctx)
		defer cancel()
		chunks := make(chan pendingChunk)
		release, err := b.openStreamCallback(call, callbacks, limits, chunks, &params.ParamsBase)
		if err != nil {
			fail(err)
			return
		}
		defer release()
		done := make(chan struct{})
		var completion streamCompletion
		go func() {
			value, err := b.sendInvocation(call, params)
			completion = streamCompletion{value: value, err: err}
			close(done)
		}()

		defer func() { cancel(); <-done }()
		for {
			select {
			case chunk := <-chunks:
				consumed := yield(StreamValue[jsontext.Value, jsontext.Value]{chunk: new(chunk.value)}, nil)
				if !chunk.acknowledge(call, consumed, done) {
					return
				}
			case <-done:
				result, err := completion.result(limits.MaxResponseBytes)
				refusal, refused := errors.AsType[*framecall.Refusal](err)
				switch {
				case err == nil:
					yield(StreamValue[jsontext.Value, jsontext.Value]{result: new(result)}, nil)
				case refused:
					yield(StreamValue[jsontext.Value, jsontext.Value]{}, refusal)
				default:
					fail(err)
				}
				return
			case <-call.Done():
				fail(context.Cause(call))
				return
			}
		}
	}
}

func (b *Binding) streamParams(ctx context.Context, callbacks *Callbacks, id CommandID, input framevalue.JSON, metadata sdk.ParamsBase) (*invokeParams, error) {
	if b == nil || b.method == nil || callbacks == nil || !b.method.Streaming() {
		return nil, errors.New("plugin: streaming binding and callback owner are required")
	}
	return b.invocationParams(ctx, id, input, metadata)
}

func (b *Binding) openStreamCallback(call context.Context, callbacks *Callbacks, limits CallbackLimits, chunks chan pendingChunk, metadata *sdk.ParamsBase) (func(), error) {
	receiver, err := b.streamReceiver(call, chunks, limits)
	if err != nil {
		return nil, err
	}
	ref, release, err := callbacks.Open(call, b.session, limits, receiver)
	if err != nil {
		return nil, err
	}
	if err := metadata.Set(StreamMetadataKey, ref); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func (m *StreamingMethod[P, C, R]) StreamWithMetadata(ctx context.Context, binding *Binding, callbacks *Callbacks, limits CallbackLimits, id CommandID, input P, metadata sdk.ParamsBase) iter.Seq2[StreamValue[C, R], error] {
	admitted, admissionErr := framevalue.EncodeJSON(input)
	matches := m != nil && m.contract != nil && binding != nil && binding.method != nil && m.contract.Identity() == binding.method.Identity()
	source := binding.StreamWithMetadata(ctx, callbacks, limits, id, admitted, metadata)
	return func(yield func(StreamValue[C, R], error) bool) {
		if admissionErr != nil || !matches {
			yield(StreamValue[C, R]{}, errors.Join(admissionErr, errors.New("plugin: typed stream differs from captured binding")))
			return
		}
		for raw, err := range source {
			if err != nil {
				yield(StreamValue[C, R]{}, err)
				return
			}
			var value StreamValue[C, R]
			if raw.chunk != nil {
				value.chunk = new(C)
				err = json.Unmarshal(*raw.chunk, value.chunk, json.RejectUnknownMembers(true), framevalue.Numbers())
			} else {
				value.result = new(R)
				err = json.Unmarshal(*raw.result, value.result, json.RejectUnknownMembers(true), framevalue.Numbers())
			}
			if err != nil {
				yield(StreamValue[C, R]{}, errors.Join(ErrStreamUnconfirmed, err))
				return
			}
			if !yield(value, nil) {
				return
			}
		}
	}
}

package plugin

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Commands serves one backend so that a caller always learns how a command
// ended. The store owns the replies, but only this process knows which
// commands still run, so a call and a receipt of one command take turns.
type Commands struct {
	store ReceiptStore
	mu    sync.Mutex
	turns map[string]chan struct{}
}

// NewCommands takes no store for a backend that retains no replies. A caller
// that lost an answer of such a backend never learns more.
func NewCommands(store ReceiptStore) *Commands {
	return &Commands{store: store, turns: make(map[string]chan struct{})}
}

// Contribution serves a capability whose failed commands end as their receipts
// state.
func (c *Commands) Contribution(service frame.Service) (frame.Service, error) {
	if c.store == nil {
		return service, nil
	}
	return decorate(service, c.settled, c.inTurn)
}

// Receipts states how a command ended, after waiting for one that still runs.
func (c *Commands) Receipts() (frame.Service, error) {
	contract, contractErr := ReceiptsCapability()
	method, methodErr := ReceiptMethod()
	if err := errors.Join(contractErr, methodErr); err != nil {
		return frame.Service{}, err
	}
	get, err := method.ImplementQuery(func(ctx context.Context, request ReceiptRequest) (Receipt, error) {
		reply, admitted, err := c.retained(ctx, request)
		if err != nil {
			return Receipt{}, err
		}
		return EndedReceipt(reply, admitted)
	})
	if err != nil {
		return frame.Service{}, err
	}
	return frame.Implement(contract, get)
}

// retained reads what the store holds of a command that no longer runs. A
// caller asks after its own call returned. Frame has then canceled a call that
// still waits for its turn, so that call can no longer begin.
func (c *Commands) retained(ctx context.Context, request ReceiptRequest) (jsontext.Value, bool, error) {
	if err := request.Validate(); err != nil {
		return nil, false, err
	}
	end, err := c.turn(ctx, string(request.ID))
	if err != nil {
		return nil, false, err
	}
	defer end()
	if c.store == nil {
		return nil, true, nil
	}
	return c.store.Read(ctx, request)
}

// end reads how a command ended whose call failed. The store decides it, so that
// the caller is told the same as everyone who reads the receipt.
func (c *Commands) end(ctx context.Context, command frame.Invocation, failure error) (jsontext.Value, bool, error) {
	ctx = context.WithoutCancel(ctx)
	if refusal, refused := frame.RefusalOf(failure); refused {
		if err := c.store.Refuse(ctx, command, refusal); err != nil {
			return nil, false, err
		}
	}
	return c.store.Read(ctx, receiptOf(command))
}

type decorator func(frame.StreamHandler) frame.StreamHandler

// decorate wraps every call of a service. The last decorator is the outermost.
func decorate(service frame.Service, decorators ...decorator) (frame.Service, error) {
	call := frame.StreamHandler(func(ctx context.Context, invocation frame.Invocation, send frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		if send == nil {
			return service.Invoke(ctx, invocation)
		}
		return service.Stream(ctx, invocation, send)
	})
	for _, wrap := range decorators {
		call = wrap(call)
	}
	return frame.Transport{Call: call}.Bind(service.Capability())
}

func (c *Commands) inTurn(call frame.StreamHandler) frame.StreamHandler {
	return func(ctx context.Context, invocation frame.Invocation, send frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		if invocation.Kind() != frame.Command {
			return call(ctx, invocation, send)
		}
		end, err := c.turn(ctx, invocation.CommandID())
		if err != nil {
			return framevalue.JSON{}, err
		}
		defer end()
		return call(ctx, invocation, send)
	}
}

func (c *Commands) settled(call frame.StreamHandler) frame.StreamHandler {
	return func(ctx context.Context, invocation frame.Invocation, send frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		value, err := call(ctx, invocation, send)
		if err == nil || invocation.Kind() != frame.Command {
			return value, err
		}
		reply, admitted, readErr := c.end(ctx, invocation, err)
		_, refused := frame.RefusalOf(err)
		switch {
		case readErr != nil:
			return value, errors.Join(err, readErr)
		case len(reply) != 0:
			return DecodeReply[framevalue.JSON](reply)
		case admitted || refused:
			return value, err
		default:
			// Frame marks every failure of a handler as an unknown outcome.
			return value, Failed(errors.New(strings.TrimPrefix(err.Error(), frame.ErrOutcomeUnknown.Error()+": ")))
		}
	}
}

// turn waits until nothing else uses the command id. Frame answers a canceled
// caller before the command has ended.
func (c *Commands) turn(ctx context.Context, id string) (end func(), err error) {
	for {
		c.mu.Lock()
		ended, taken := c.turns[id]
		if !taken {
			ended = make(chan struct{})
			c.turns[id] = ended
			c.mu.Unlock()
			return func() {
				c.mu.Lock()
				delete(c.turns, id)
				c.mu.Unlock()
				close(ended)
			}, nil
		}
		c.mu.Unlock()
		select {
		case <-ended:
		case <-ctx.Done():
			return nil, frame.ContextError(ctx)
		}
	}
}

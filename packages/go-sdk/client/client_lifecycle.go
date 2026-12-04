package client

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/sse"
	"golang.org/x/text/encoding"
)

// A returned but unconsumed iterator must not retain a socket.
type remoteCall struct {
	client    *Client
	ctx       context.Context
	cancel    context.CancelCauseFunc
	mu        sync.Mutex
	body      io.ReadCloser
	stop      func() bool
	closeDone chan struct{}
}

func (r *Client) begin(parent context.Context) (*remoteCall, error) {
	r.mu.Lock()
	if r.closeDone != nil {
		r.mu.Unlock()
		return nil, ErrClosed
	}
	ctx, cancel := context.WithCancelCause(parent)
	call := &remoteCall{client: r, ctx: ctx, cancel: cancel}
	r.calls[call] = struct{}{}
	r.mu.Unlock()
	stop := context.AfterFunc(ctx, func() { call.finish(nil) })
	call.mu.Lock()
	if call.closeDone != nil {
		stop()
	} else {
		call.stop = stop
	}
	call.mu.Unlock()
	return call, nil
}

func (c *remoteCall) attach(response *http.Response) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closeDone != nil {
		_ = response.Body.Close()
		return c.contextError()
	}
	c.body = response.Body
	return nil
}

func (c *remoteCall) finish(cause error) {
	c.mu.Lock()
	if done := c.closeDone; done != nil {
		c.mu.Unlock()
		<-done
		return
	}
	done := make(chan struct{})
	c.closeDone = done
	body, stop := c.body, c.stop
	c.cancel(cause)
	c.mu.Unlock()
	if stop != nil {
		stop()
	}
	if body != nil {
		_ = body.Close()
	}
	c.client.mu.Lock()
	delete(c.client.calls, c)
	close(done)
	c.client.mu.Unlock()
}

func (c *remoteCall) contextError() error {
	err := frame.ContextError(c.ctx)
	if err != nil && context.Cause(c.ctx) == ErrClosed {
		return ErrClosed
	}
	return err
}

func (c *remoteCall) readError(err error) error {
	if cancellation := c.contextError(); cancellation != nil {
		return cancellation
	}
	if err == nil {
		return nil
	}
	if errors.Is(err, encoding.ErrInvalidUTF8) || errors.Is(err, sse.ErrEventTooLarge) || errors.Is(err, sse.ErrLineTooLong) {
		return invalidRemote("invalid or oversized sse frame")
	}
	if errors.Is(err, protocol.ErrInvalidResponse) {
		return err
	}
	if problem, ok := errors.AsType[*TransportError](err); ok {
		if problem.StatusCode == http.StatusRequestTimeout || problem.StatusCode == http.StatusTooManyRequests || problem.StatusCode >= http.StatusInternalServerError {
			return errors.Join(ErrDisconnected, err)
		}
		return err
	}
	if connectionLost(err) {
		return errors.Join(ErrDisconnected, err)
	}
	return err
}

func connectionLost(err error) bool {
	_, socketError := errors.AsType[*net.OpError](err)
	_, dnsError := errors.AsType[*net.DNSError](err)
	timeout, isNetError := errors.AsType[net.Error](err)
	return socketError || dnsError || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, net.ErrClosed) || isNetError && timeout.Timeout()
}

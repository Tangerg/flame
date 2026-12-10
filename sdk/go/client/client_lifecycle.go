package client

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"

	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/sse"
	"golang.org/x/text/encoding"
)

type remoteCall struct {
	client *Client
	ctx    context.Context
	cancel context.CancelCauseFunc
	done   chan struct{}
}

func (r *Client) begin(parent context.Context) (*remoteCall, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closeDone != nil {
		return nil, ErrClosed
	}
	ctx, cancel := context.WithCancelCause(parent)
	call := &remoteCall{client: r, ctx: ctx, cancel: cancel, done: make(chan struct{})}
	r.calls[call] = struct{}{}
	return call, nil
}

func (c *remoteCall) finish(body io.ReadCloser) {
	c.cancel(nil)
	if body != nil {
		_ = body.Close()
	}
	c.client.mu.Lock()
	delete(c.client.calls, c)
	close(c.done)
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

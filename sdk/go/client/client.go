package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/httpguard"
)

var ErrClosed = errors.New("runtime: client is closed")

// ErrAcknowledgementUnknown never authorizes an automatic retry or a new command
// identity: preserve the original input and idempotency identity.
var ErrAcknowledgementUnknown = errors.New("runtime: command acknowledgement is unknown")

// ErrDisconnected may justify reconnecting a read or subscription, never
// replaying an uncertain command.
var ErrDisconnected = errors.New("runtime: disconnected")

// ErrInsecureEndpoint refuses to send a token in the clear to another machine.
var ErrInsecureEndpoint = errors.New("runtime: bearer credentials require HTTPS outside loopback")

type RemoteConfig struct {
	Endpoint        string
	Token           string
	MaxMessageBytes int
}

// Closing a Client never stops the Runtime or cancels an accepted Run. Calls are
// safe concurrently; do not copy a Client.
type Client struct {
	scope           atomic.Pointer[string]
	endpoint        string
	token           string
	runtime         map[string]frameBinding
	http            *http.Client
	maxMessageBytes int
	mu              sync.Mutex
	closeDone       chan struct{}
	calls           map[*remoteCall]struct{}
}

func Connect(ctx context.Context, cfg RemoteConfig) (*Client, error) {
	transport, err := cloneDefaultTransport()
	if err != nil {
		return nil, err
	}
	return connect(ctx, cfg, transport)
}

// A private clone keeps this client's idle connections out of the process
// default transport while using the standard dialing and proxy policy.
func cloneDefaultTransport() (*http.Transport, error) {
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("runtime: http.DefaultTransport is %T, not *http.Transport", http.DefaultTransport)
	}
	return transport.Clone(), nil
}

func connect(ctx context.Context, cfg RemoteConfig, transport *http.Transport) (*Client, error) {
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	endpoint, err := httpguard.ParseEndpoint(cfg.Endpoint)
	if err != nil || endpoint.HasQuery() || endpoint.HasFragment() {
		return nil, errors.New("runtime: endpoint must be an absolute http or https base url without credentials, query, or fragment")
	}
	if cfg.Token != "" && !endpoint.Secure() && !endpoint.Loopback() {
		return nil, ErrInsecureEndpoint
	}
	if err := validateHeaderValue(headerAuthorization, cfg.Token); err != nil {
		return nil, err
	}
	if cfg.MaxMessageBytes < 0 {
		return nil, errors.New("runtime: max message bytes must not be negative")
	}
	if cfg.MaxMessageBytes == 0 {
		cfg.MaxMessageBytes = protocol.MaximumMessageBytes
	}
	client := &Client{
		endpoint: endpoint.CanonicalBase(), token: cfg.Token, calls: make(map[*remoteCall]struct{}),
		maxMessageBytes: cfg.MaxMessageBytes,
		http: &http.Client{
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	return client, nil
}

func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	if done := c.closeDone; done != nil {
		c.mu.Unlock()
		<-done
		return nil
	}
	done := make(chan struct{})
	c.closeDone = done
	calls := make([]*remoteCall, 0, len(c.calls))
	for call := range c.calls {
		calls = append(calls, call)
	}
	c.mu.Unlock()
	for _, call := range calls {
		call.cancel(ErrClosed)
	}
	for _, call := range calls {
		<-call.done
	}
	if c.http != nil {
		c.http.CloseIdleConnections()
	}
	close(done)
	return nil
}

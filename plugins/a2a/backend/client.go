package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
)

const maxResponseBytes = 2 << 20

var errResponseLimit = errors.New("a2a: response exceeds the byte limit")

type remoteError struct {
	operation string
	cause     error
}

func (e *remoteError) Error() string { return "a2a: " + e.operation + " failed" }
func (e *remoteError) Unwrap() error { return e.cause }

const (
	discoveryTimeout = 15 * time.Second
	rpcTimeout       = 30 * time.Second
)

func (a agent) discover(ctx context.Context) (*a2aclient.Client, a2a.AgentInterface, error) {
	card, err := a.endpoint.Resolve(ctx)
	if err != nil {
		return nil, a2a.AgentInterface{}, &remoteError{operation: "card discovery", cause: err}
	}
	offered := slices.DeleteFunc(card.SupportedInterfaces, func(iface *a2a.AgentInterface) bool {
		return iface != nil && len(iface.URL) > maxEndpointBytes
	})
	client, selected, err := a.endpoint.Connect(ctx, offered...)
	if err != nil {
		return nil, a2a.AgentInterface{}, &remoteError{operation: "endpoint admission", cause: err}
	}
	return client, selected, nil
}

func (a agent) connect(ctx context.Context, endpoint a2a.AgentInterface) (*a2aclient.Client, error) {
	client, _, err := a.endpoint.Connect(ctx, &endpoint)
	if err != nil {
		return nil, &remoteError{operation: "bound endpoint admission", cause: err}
	}
	return client, nil
}

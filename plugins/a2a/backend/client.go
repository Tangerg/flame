package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/httporigin"
	"github.com/Tangerg/flame/packages/go-sdk/httpresponse"
	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2aclient/agentcard"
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
	maxAgentCardBytes = 1 << 20
	maxCardRedirects  = 10
	discoveryTimeout  = 15 * time.Second
	rpcTimeout        = 30 * time.Second
)

func (a agent) discover(ctx context.Context) (*a2aclient.Client, a2a.AgentInterface, error) {
	httpClient := httpresponse.NewClient(maxAgentCardBytes, errResponseLimit)
	httpClient.Timeout = discoveryTimeout
	httpClient.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		origin, err := httporigin.FromURL(request.URL)
		if err != nil || origin != a.cardOrigin || len(via) >= maxCardRedirects {
			return errors.New("a2a: agent card redirect is outside its origin or limit")
		}
		return nil
	}
	card, err := agentcard.NewResolver(httpClient).Resolve(ctx, a.cardURL)
	if err != nil {
		return nil, a2a.AgentInterface{}, &remoteError{operation: "card discovery", cause: err}
	}
	client, selected, err := a.newClient(ctx, card.SupportedInterfaces)
	if err != nil {
		return nil, a2a.AgentInterface{}, &remoteError{operation: "endpoint admission", cause: err}
	}
	return client, selected, nil
}

func (a agent) connect(ctx context.Context, endpoint a2a.AgentInterface) (*a2aclient.Client, error) {
	client, _, err := a.newClient(ctx, []*a2a.AgentInterface{&endpoint})
	if err != nil {
		return nil, &remoteError{operation: "bound endpoint admission", cause: err}
	}
	return client, nil
}

type rpcEndpoint struct {
	url   *url.URL
	query url.Values
}

const historyLengthQueryParam = "historyLength"

func (a agent) admitEndpoint(endpoint *a2a.AgentInterface) (rpcEndpoint, bool) {
	if endpoint == nil {
		return rpcEndpoint{}, false
	}
	u, origin, err := parseEndpoint(endpoint.URL)
	if err != nil || !slices.Contains(a.origins, origin) {
		return rpcEndpoint{}, false
	}
	switch endpoint.ProtocolBinding {
	case a2a.TransportProtocolJSONRPC:
		return rpcEndpoint{url: u}, true
	case a2a.TransportProtocolHTTPJSON:
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil || query.Has(historyLengthQueryParam) {
			return rpcEndpoint{}, false
		}
		return rpcEndpoint{url: u, query: query}, true
	default:
		return rpcEndpoint{}, false
	}
}

func (a agent) newClient(ctx context.Context, offered []*a2a.AgentInterface) (*a2aclient.Client, a2a.AgentInterface, error) {
	// The SDK logs failed transport URLs during fallback, so only admitted endpoints reach transport selection.
	admitted := make([]*a2a.AgentInterface, 0, len(offered))
	routes := make(map[a2a.AgentInterface]rpcEndpoint, len(offered))
	for _, endpoint := range offered {
		if route, ok := a.admitEndpoint(endpoint); ok {
			admitted = append(admitted, endpoint)
			routes[*endpoint] = route
		}
	}
	if len(admitted) == 0 {
		return nil, a2a.AgentInterface{}, errors.New("a2a: no admitted RPC endpoint")
	}
	client := httpresponse.NewClient(maxResponseBytes, errResponseLimit)
	client.Timeout = rpcTimeout
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errors.New("a2a: RPC redirects cannot replace the selected task endpoint")
	}
	var selected a2a.AgentInterface
	var gateway gatewayQueryInterceptor
	factory := a2aclient.TransportFactoryFn(func(_ context.Context, _ *a2a.AgentCard, endpoint *a2a.AgentInterface) (a2aclient.Transport, error) {
		selected = *endpoint
		if endpoint.ProtocolBinding == a2a.TransportProtocolJSONRPC {
			return a2aclient.NewJSONRPCTransport(endpoint.URL, client), nil
		}
		route := routes[selected]
		gateway.params = route.query
		return a2aclient.NewRESTTransport(route.url, client), nil
	})
	connected, err := a2aclient.NewFromEndpoints(ctx, admitted,
		a2aclient.WithDefaultsDisabled(),
		a2aclient.WithTransport(a2a.TransportProtocolJSONRPC, factory),
		a2aclient.WithTransport(a2a.TransportProtocolHTTPJSON, factory),
		a2aclient.WithCallInterceptors(&gateway),
	)
	return connected, selected, err
}

type gatewayQueryInterceptor struct {
	a2aclient.PassthroughInterceptor
	params url.Values
}

func (g *gatewayQueryInterceptor) Before(ctx context.Context, _ *a2aclient.Request) (context.Context, any, error) {
	// The REST transport replaces the base URL query with the operation's query.
	return a2aclient.AttachHTTPQueryParams(ctx, g.params), nil, nil
}

package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/environment"
	"github.com/Tangerg/flame/sdk/go/procgroup"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/go-sdk/auth"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/httpguard"
)

var errNoAnswer = errors.New("mcp: the server took too long to answer")

// answering is the time that a server has to connect and to list its Tools.
func answering(ctx context.Context, server mcpserver.Server) (context.Context, context.CancelFunc) {
	return context.WithTimeoutCause(ctx, server.HandshakeMS.Duration(), errNoAnswer)
}

func dial(
	ctx context.Context,
	lifetime context.Context,
	client *sdk.Client,
	server mcpserver.Server,
	host []string,
	oauth auth.OAuthHandler,
) (*sdk.ClientSession, sessionCleanup, error) {
	if err := server.Validate(); err != nil {
		return nil, nil, err
	}
	if oauth != nil {
		if _, eligible := server.OAuthTarget(); !eligible {
			return nil, nil, fmt.Errorf("mcp server %q: OAuth requires HTTP transport without static authorization", server.Name)
		}
	}
	connection := &dialedConnection{client: client, server: server, host: host, oauth: oauth}
	session, cancelLifetime, err := connectSession(ctx, lifetime, connection.connect)
	cleanup := connection.cleanup(cancelLifetime)
	if err != nil {
		return nil, nil, errors.Join(err, cleanup())
	}
	return session, cleanup, nil
}

type dialedConnection struct {
	client *sdk.Client
	server mcpserver.Server
	host   []string
	oauth  auth.OAuthHandler
	stop   func() error
}

func (d *dialedConnection) connect(ctx context.Context) (*sdk.ClientSession, error) {
	cfg := d.server
	switch connection := cfg.Connection.(type) {
	case mcpserver.HTTPConnection:
		httpClient, err := endpointHTTPClient(ctx, cfg, connection)
		if err != nil {
			return nil, fmt.Errorf("mcp server %q: build HTTP client: %w", cfg.Name, err)
		}
		transport := &sdk.StreamableClientTransport{
			Endpoint:     connection.URL,
			HTTPClient:   httpClient,
			OAuthHandler: d.oauth,
			MaxEventSize: maxMCPResponseFrameBytes,
		}
		session, err := d.client.Connect(ctx, transport, nil)
		return session, authorizationFailure(cfg, err)
	case mcpserver.StdioConnection:
		cmd := exec.CommandContext(ctx, connection.Command, connection.Args...)
		configured, err := connection.Environment(cfg.Connector, cfg.Name)
		if err != nil {
			return nil, err
		}
		cmd.Env = environment.With(d.host, configured...)
		cmd.Dir = connection.Dir
		d.stop = procgroup.Prepare(cmd)
		return d.client.Connect(ctx, &sdk.CommandTransport{Command: cmd}, nil)
	default:
		return nil, fmt.Errorf("mcp: unknown transport %q", cfg.Transport())
	}
}

func (d *dialedConnection) cleanup(cancelLifetime context.CancelFunc) sessionCleanup {
	return func() error {
		if cancelLifetime != nil {
			cancelLifetime()
		}
		if d.stop == nil {
			return nil
		}
		if err := d.stop(); err != nil {
			return fmt.Errorf("mcp: stop stdio process group: %w", err)
		}
		return nil
	}
}

type sessionCleanup func() error

func connectSession(
	handshake context.Context,
	lifetime context.Context,
	connect func(context.Context) (*sdk.ClientSession, error),
) (_ *sdk.ClientSession, release context.CancelFunc, _ error) {
	if handshake == nil {
		return nil, nil, errors.New("mcp: handshake context is required")
	}
	if lifetime == nil {
		return nil, nil, errors.New("mcp: session lifetime is required")
	}
	lifetimeCtx, cancelLifetime := context.WithCancel(lifetime)
	defer func() {
		if release == nil {
			cancelLifetime()
		}
	}()
	stopHandshake := context.AfterFunc(handshake, cancelLifetime)
	defer stopHandshake()
	if err := errors.Join(frame.ContextError(handshake), frame.ContextError(lifetime)); err != nil {
		return nil, nil, err
	}

	session, err := connect(lifetimeCtx)
	stopHandshake()
	lifetimeErr := errors.Join(frame.ContextError(handshake), frame.ContextError(lifetime))
	if err != nil {
		return nil, nil, errors.Join(err, lifetimeErr)
	}
	if lifetimeErr != nil {
		cancelLifetime()
		return nil, nil, errors.Join(lifetimeErr, session.Close())
	}
	return session, cancelLifetime, nil
}

const (
	maxMCPResponseFrameBytes = 64 << 20
	sessionHeader            = "Mcp-Session-Id"
)

var (
	errCrossOrigin              = errors.New("mcp: cross-origin request blocked")
	errMCPResponseFrameTooLarge = errors.New("mcp: response frame too large")
)

func endpointHTTPClient(lifetime context.Context, server mcpserver.Server, connection mcpserver.HTTPConnection) (*http.Client, error) {
	endpoint, err := httpguard.ParseEndpoint(connection.URL)
	if err != nil {
		return nil, err
	}
	authorization, headers, err := connection.Credentials(server.Connector, server.Name)
	if err != nil {
		return nil, err
	}
	origin := endpoint.Origin()
	transport := &headerRoundTripper{
		lifetime:      lifetime,
		origin:        origin,
		authorization: authorization,
		headers:       headers,
		base:          http.DefaultTransport,
	}
	return &http.Client{Transport: transport, CheckRedirect: checkRedirect}, nil
}

type headerRoundTripper struct {
	lifetime      context.Context
	origin        httpguard.Origin
	authorization string
	headers       map[string]string
	base          http.RoundTripper
}

func (h *headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if call := cancelledCall(req); call != nil {
		defer call.notify()
	}
	request, err := h.bindRequest(req)
	if err != nil {
		if req.Body != nil {
			err = errors.Join(err, req.Body.Close())
		}
		return nil, err
	}
	response, err := h.base.RoundTrip(request)
	if response != nil {
		recordCallStatus(request, response)
		httpguard.FrameLimit{MaxBytes: maxMCPResponseFrameBytes, TooLarge: errMCPResponseFrameTooLarge}.Limit(response, httpguard.BodyDocumentOrEvents)
	}
	return response, err
}

func (h *headerRoundTripper) bindRequest(req *http.Request) (*http.Request, error) {
	if err := h.validateTarget(req.URL); err != nil {
		return nil, err
	}
	// The SDK detaches the notice that cancels a call, so it can come after the
	// lifetime has ended. It is worth sending only to a server that keeps a
	// session: such a server closes the session once it has let go of the call.
	if req.Header.Get(sessionHeader) == "" {
		if err := h.lifetime.Err(); err != nil {
			return nil, err
		}
	}
	r := req.Clone(req.Context())
	for k, v := range h.headers {
		r.Header.Set(k, v)
	}
	if h.authorization != "" {
		r.Header.Set("Authorization", h.authorization)
	}
	return r, nil
}

var errStaticAuthorizationRejected = errors.New("mcp: static authorization was rejected")

func authorizationFailure(server mcpserver.Server, err error) error {
	status, ok := errors.AsType[*sdk.HTTPError](err)
	if !ok || status.StatusCode != http.StatusUnauthorized {
		return err
	}
	if _, interactive := server.OAuthTarget(); interactive {
		return errors.Join(mcpserver.ErrAuthorizationRequired, err)
	}
	return errors.Join(errStaticAuthorizationRejected, err)
}

func rejectAuthorizationChallenge(response *http.Response) error {
	return errors.Join(fmt.Errorf("mcp: server returned HTTP %d", response.StatusCode), response.Body.Close())
}

func (h *headerRoundTripper) validateTarget(target *url.URL) error {
	origin, err := httpguard.NewOrigin(target)
	if err != nil {
		return fmt.Errorf("%w: %w", errCrossOrigin, err)
	}
	if origin != h.origin {
		return fmt.Errorf("%w: target origin %s differs from configured origin %s",
			errCrossOrigin, origin, h.origin)
	}
	return nil
}

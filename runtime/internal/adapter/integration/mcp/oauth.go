package mcp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/go-sdk/auth"
	"github.com/Tangerg/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

const (
	oauthCallbackPath            = "/callback"
	oauthServerReadHeaderTimeout = 5 * time.Second
	oauthServerShutdownTimeout   = time.Second
)

type oauthCallback struct {
	response auth.AuthorizationResult
	err      error
}

type oauthFlow struct {
	url         string
	ready       func()
	redirectURI string
	server      *http.Server
	mu          sync.Mutex
	state       string
	result      chan oauthCallback
	serveDone   chan error
}

const (
	oauthCodeParameter   = "code"
	oauthStateParameter  = "state"
	oauthIssuerParameter = "iss"
	oauthErrorParameter  = "error"
)

func newOAuthFlow(ctx context.Context) (*oauthFlow, error) {
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("mcp oauth: bind callback server: %w", err)
	}
	f := &oauthFlow{
		redirectURI: fmt.Sprintf("http://%s%s", ln.Addr().String(), oauthCallbackPath),
		result:      make(chan oauthCallback, 1),
		serveDone:   make(chan error, 1),
	}
	mux := http.NewServeMux()
	mux.HandleFunc(oauthCallbackPath, f.handleCallback)
	f.server = &http.Server{Handler: mux, ReadHeaderTimeout: oauthServerReadHeaderTimeout}
	go func() { f.serveDone <- f.server.Serve(ln) }()
	return f, nil
}

func (o *oauthFlow) handleCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	cb, err := parseAuthorizationResponse(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "invalid authorization response", http.StatusBadRequest)
		return
	}
	o.mu.Lock()
	if o.state == "" || cb.response.State != o.state {
		o.mu.Unlock()
		http.Error(w, "authorization attempt does not match", http.StatusBadRequest)
		return
	}
	o.state = ""
	o.result <- cb
	o.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if cb.err != nil {
		_, _ = w.Write([]byte(oauthResultHTML("Authorization failed — you can close this tab.")))
	} else {
		_, _ = w.Write([]byte(oauthResultHTML("Authorization response received — return to Flame to check the result.")))
	}
}

func parseAuthorizationResponse(rawQuery string) (oauthCallback, error) {
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return oauthCallback{}, fmt.Errorf("mcp oauth: invalid callback encoding: %w", err)
	}
	for name, values := range q {
		if !utf8.ValidString(name) || slices.ContainsFunc(values, func(value string) bool { return !utf8.ValidString(value) }) {
			return oauthCallback{}, errors.New("mcp oauth: callback fields must be UTF-8")
		}
	}
	cb := oauthCallback{response: auth.AuthorizationResult{
		Code: q.Get(oauthCodeParameter), State: q.Get(oauthStateParameter), Iss: q.Get(oauthIssuerParameter),
	}}
	denied := q.Get(oauthErrorParameter)
	repeated := len(q[oauthCodeParameter]) > 1 || len(q[oauthErrorParameter]) > 1 || len(q[oauthIssuerParameter]) > 1
	answered := (denied == "") != (cb.response.Code == "")
	if len(q[oauthStateParameter]) != 1 || repeated || !answered {
		return oauthCallback{}, errors.New("mcp oauth: invalid authorization response")
	}
	if denied != "" {
		cb.err = mcpapp.ErrAuthorizationDenied
	}
	return cb, nil
}

func (o *oauthFlow) fetch(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
	return o.waitForCallback(ctx, args.URL, func(_ context.Context, address string) error {
		o.mu.Lock()
		o.url = address
		o.mu.Unlock()
		if o.ready != nil {
			o.ready()
		}
		return nil
	})
}

// Only an address on this computer may use plain HTTP.
func validAuthorizationEndpoint(endpoint *url.URL) bool {
	host := endpoint.Hostname()
	if host == "" || endpoint.User != nil || endpoint.Fragment != "" {
		return false
	}
	loopback := host == "localhost" || net.ParseIP(host).IsLoopback()
	return endpoint.Scheme == "https" || endpoint.Scheme == "http" && loopback
}

func (o *oauthFlow) waitForCallback(ctx context.Context, authorizationURL string, launch func(context.Context, string) error) (*auth.AuthorizationResult, error) {
	endpoint, err := url.Parse(authorizationURL)
	if err != nil || !validAuthorizationEndpoint(endpoint) {
		return nil, errors.New("mcp oauth: invalid authorization endpoint")
	}
	state := endpoint.Query().Get(oauthStateParameter)
	if state == "" {
		return nil, errors.New("mcp oauth: authorization URL lacks state")
	}
	o.mu.Lock()
	o.state = state
	o.mu.Unlock()
	defer func() { o.mu.Lock(); o.state = ""; o.url = ""; o.mu.Unlock() }()
	if err := launch(ctx, authorizationURL); err != nil {
		return nil, fmt.Errorf("mcp oauth: deliver authorization prompt: %w", err)
	}
	select {
	case cb := <-o.result:
		if cb.err != nil {
			return nil, cb.err
		}
		return &cb.response, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (o *oauthFlow) close(ctx context.Context) error {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), oauthServerShutdownTimeout)
	defer cancel()
	shutdownErr := o.server.Shutdown(shutdownCtx)
	var forceErr error
	if shutdownErr != nil {
		forceErr = o.server.Close()
	}
	serveErr := <-o.serveDone
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	if err := errors.Join(shutdownErr, forceErr, serveErr); err != nil {
		return fmt.Errorf("mcp oauth: close callback server: %w", err)
	}
	return nil
}

type authorizationAttemptHandler struct {
	handler  *auth.AuthorizationCodeHandler
	attempt  context.Context
	finish   context.CancelFunc
	exchange oauthExchange
	mu       sync.Mutex
}

func (h *authorizationAttemptHandler) TokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	selected, err := h.selectedSource(ctx)
	if err != nil || selected == nil {
		return nil, err
	}
	return selected.TokenSource(ctx)
}

// Only the source selected by the SDK after a successful exchange can
// supply requests or commit the grant. The factory below owns its type.
func (h *authorizationAttemptHandler) selectedSource(ctx context.Context) (*sessionTokenSource, error) {
	source, err := h.handler.TokenSource(ctx)
	if err != nil || source == nil {
		return nil, err
	}
	selected, ok := source.(*sessionTokenSource)
	if !ok || selected == nil {
		return nil, errors.New("mcp oauth: unexpected token source")
	}
	return selected, nil
}

func (h *authorizationAttemptHandler) Authorize(ctx context.Context, request *http.Request, response *http.Response) error {
	// A simultaneous challenge could replace the browser callback or the SDK's selected token.
	if !h.mu.TryLock() {
		return rejectAuthorizationChallenge(response)
	}
	defer h.mu.Unlock()
	if h.attempt.Err() != nil {
		return rejectAuthorizationChallenge(response)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(h.attempt, cancel)
	defer stop()
	return h.handler.Authorize(ctx, request, response)
}

func (h *authorizationAttemptHandler) admit(ctx context.Context) error {
	// A challenge still using the browser cannot hold the connection owner.
	if !h.mu.TryLock() {
		return errors.New("mcp oauth: a challenge is still in progress")
	}
	defer h.mu.Unlock()
	source, err := h.selectedSource(ctx)
	if err != nil || source == nil {
		return err
	}
	return source.admit(ctx, h.exchange)
}

func newOAuthHandler(
	ctx, lifetime context.Context,
	redirectURI string,
	fetch auth.AuthorizationCodeFetcher,
	store oauthSessionStore,
	target mcpserver.OAuthTarget,
) (*authorizationAttemptHandler, error) {
	if lifetime == nil {
		return nil, errors.New("mcp oauth: lifetime is required")
	}
	claim, err := store.BeginOAuthExchange(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("mcp oauth: begin exchange for %q: %w", target.Name, err)
	}
	config := &auth.AuthorizationCodeHandlerConfig{
		Client: oauthHTTPClient(),
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{
				ClientName:              "Flame",
				RedirectURIs:            []string{redirectURI},
				GrantTypes:              []string{"authorization_code", "refresh_token"},
				ResponseTypes:           []string{"code"},
				TokenEndpointAuthMethod: "none",
			},
		},
		RedirectURL:              redirectURI,
		AuthorizationCodeFetcher: fetch,
		RequestRefreshToken:      true,
		NewTokenSource: func(tokenCtx context.Context, cfg *oauth2.Config, token *oauth2.Token) (oauth2.TokenSource, error) {
			refreshCtx := lifetime
			if client := tokenCtx.Value(oauth2.HTTPClient); client != nil {
				refreshCtx = context.WithValue(refreshCtx, oauth2.HTTPClient, client)
			}
			return &sessionTokenSource{lifetime: refreshCtx, config: cfg, current: token}, nil
		},
	}
	handler, err := auth.NewAuthorizationCodeHandler(config)
	if err != nil {
		return nil, err
	}
	attempt, finish := context.WithCancel(ctx)
	exchange := oauthExchange{store: store, server: target.Name, claim: claim}
	return &authorizationAttemptHandler{handler: handler, attempt: attempt, finish: finish, exchange: exchange}, nil
}

// The issuer can differ from the MCP resource; form credentials must not follow a
// redirect to another origin.
func oauthHTTPClient() *http.Client { return &http.Client{CheckRedirect: checkRedirect} }

func oauthResultHTML(msg string) string {
	return "<!doctype html><meta charset=utf-8><title>Flame</title>" +
		`<body style="font:14px system-ui;display:grid;place-items:center;height:100vh;margin:0">` +
		"<p>" + msg + "</p></body>"
}

func (o *oauthFlow) address() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.state == "" {
		return ""
	}
	return o.url
}

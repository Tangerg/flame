package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/go-sdk/auth"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"golang.org/x/oauth2"
)

func TestOAuthGrantFollowsConnectionAdmission(t *testing.T) {
	t.Run("verified candidate", func(t *testing.T) { testOAuthCodeExchange(t, true) })
	t.Run("tool discovery refused", func(t *testing.T) { testOAuthCodeExchange(t, false) })
}

func testOAuthCodeExchange(t *testing.T, admit bool) {
	t.Helper()
	const (
		resourcePath       = "/mcp"
		metadataPath       = "/resource-metadata"
		issuerMetadataPath = "/.well-known/oauth-authorization-server"
		registerPath       = "/register"
		authorizationPath  = "/authorize"
		tokenPath          = "/token"
		clientID           = "issued-client-fixture"
		code               = "issued-code-fixture"
		access             = "issued-access-fixture"
		refresh            = "issued-refresh-fixture"
		previousAccess     = "previous-access-fixture"
		previousRefresh    = "previous-refresh-fixture"
		toolName           = "read-fixture"
	)
	ctx := t.Context()
	signInCtx, finish := context.WithCancel(ctx)
	defer finish()
	flow, err := newOAuthFlow(signInCtx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := flow.close(ctx); err != nil {
			t.Error(err)
		}
	})
	var exchanges atomic.Int32
	newResource := func(refuseTools bool) http.Handler {
		server := sdk.NewServer(&sdk.Implementation{Name: "oauth-resource-fixture", Version: "1"}, nil)
		if refuseTools {
			server.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
				return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
					if _, listing := request.(*sdk.ListToolsRequest); listing {
						return nil, errors.New("refused candidate Tool discovery")
					}
					return next(ctx, method, request)
				}
			})
		}
		sdk.AddTool(server, &sdk.Tool{Name: toolName}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
			return &sdk.CallToolResult{}, nil, nil
		})
		return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	}
	originalResource, candidateResource := newResource(false), newResource(!admit)
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := "http://" + r.Host
		w.Header().Set("Content-Type", "application/json")
		var err error
		switch r.URL.Path {
		case resourcePath:
			switch r.Header.Get("Authorization") {
			case "Bearer " + previousAccess:
				originalResource.ServeHTTP(w, r)
				return
			case "Bearer " + access:
				candidateResource.ServeHTTP(w, r)
				return
			}
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata=%q`, origin+metadataPath))
			w.WriteHeader(http.StatusUnauthorized)
		case metadataPath:
			_, err = fmt.Fprintf(w, `{"resource":%q,"authorization_servers":[%q]}`, origin+resourcePath, origin)
		case issuerMetadataPath:
			_, err = fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":%q,"token_endpoint":%q,"registration_endpoint":%q,"code_challenge_methods_supported":["S256"]}`, origin, origin+authorizationPath, origin+tokenPath, origin+registerPath)
		case registerPath:
			w.WriteHeader(http.StatusCreated)
			_, err = fmt.Fprintf(w, `{"client_id":%q,"token_endpoint_auth_method":"none"}`, clientID)
		case authorizationPath:
			query := r.URL.Query()
			if query.Get("redirect_uri") != flow.redirectURI || query.Get("state") == "" || query.Get("code_challenge") == "" {
				t.Error("authorization request omitted its callback proof")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			callback := url.Values{"code": {code}, "state": {query.Get("state")}}
			http.Redirect(w, r, flow.redirectURI+"?"+callback.Encode(), http.StatusFound)
		case tokenPath:
			exchanges.Add(1)
			if err := r.ParseForm(); err != nil || r.PostForm.Get("code") != code || r.PostForm.Get("client_id") != clientID || r.PostForm.Get("code_verifier") == "" {
				t.Error("token exchange omitted its authorization proof")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, err = fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q,"token_type":"Bearer","expires_in":3600}`, access, refresh)
		default:
			http.NotFound(w, r)
		}
		if err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(issuer.Close)

	endpoint := issuer.URL + resourcePath
	target := mcpserver.OAuthTarget{Source: mcpserver.UserSource(), Name: testsupport.ServerName("issued-grant"), URL: endpoint}
	grantStore := oauthStoreFixture(t, target)
	previousToken := &oauth2.Token{AccessToken: previousAccess, RefreshToken: previousRefresh}
	originalConfig, _ := oauthSessionFixture(t, previousToken)
	originalConfig.Endpoint.AuthURL = issuer.URL + authorizationPath
	originalConfig.Endpoint.TokenURL = issuer.URL + tokenPath
	original, err := encodeOAuthSession(originalConfig, previousToken)
	if err != nil {
		t.Fatal(err)
	}
	originalClaim, err := grantStore.BeginOAuthExchange(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	originalBinding, err := grantStore.CommitOAuthGrant(ctx, target.ID(), originalClaim, original)
	if err != nil {
		t.Fatal(err)
	}
	config := ServerConfig{Server: mcpserver.Server{
		Source: target.Source, Name: target.Name, Enabled: true,
		Connection: mcpserver.HTTPConnection{URL: endpoint},
	}}
	owner, err := newConnections(ctx, ctx, []ServerConfig{config}, grantStore, pluginmcp.NewCallbacks())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.shutdown(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	})
	resolve := func(context.Context, mcpserver.ID) (*launchPermit, error) {
		return newLaunch(config, nil, nil, admission{})
	}
	current, err := owner.beginConnect(ctx, config.Server, resolve, replaceConnection)
	if err != nil {
		t.Fatal(err)
	}
	if err := current.Run(); err != nil {
		t.Fatal(err)
	}
	owner.mu.Lock()
	originalSession := owner.find(target.ID()).session
	owner.mu.Unlock()

	fetch := func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
		return flow.waitForCallback(ctx, args.URL, func(ctx context.Context, address string) error {
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
			if err != nil {
				return err
			}
			response, err := issuer.Client().Do(request)
			if err != nil {
				return err
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK {
				return fmt.Errorf("fixture callback returned HTTP %d", response.StatusCode)
			}
			_, err = io.Copy(io.Discard, response.Body)
			return err
		})
	}
	handler, err := newOAuthHandler(signInCtx, ctx, flow.redirectURI, fetch, grantStore, target)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := owner.begin(ctx, connectionPlan{
		id: config.ID(), accepts: config.SameConnection, retainSession: true,
		launch: func(owner *connections, candidate *attempt, prepared *launch) error {
			return owner.dialAndSwap(signInCtx, candidate, prepared, mcpserver.HandshakeTimeout{}, handler)
		},
	}, resolve, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = candidate.Run()
	finish()
	if (err == nil) != admit {
		t.Fatalf("candidate verification returned %v, want admission=%t", err, admit)
	}
	owner.mu.Lock()
	serving := owner.find(target.ID()).session
	owner.mu.Unlock()
	if serving == nil || (serving != originalSession) != admit {
		t.Fatal("the connection owner selected the wrong session")
	}

	payload, binding, found, err := grantStore.LoadOAuthSession(ctx, target)
	if err != nil || !found || (binding != originalBinding) != admit || exchanges.Load() != 1 {
		t.Fatalf("stored grant disagrees with admission: found=%t previous=%t exchanges=%d err=%v", found, binding == originalBinding, exchanges.Load(), err)
	}
	wantAccess, wantRefresh := access, refresh
	if !admit {
		wantAccess, wantRefresh = previousAccess, previousRefresh
	}
	_, token, err := decodeOAuthSession(payload)
	if err != nil || token.AccessToken != wantAccess || token.RefreshToken != wantRefresh {
		t.Fatalf("stored credentials disagree with admission: %v", err)
	}
	restored, err := restoreOAuthHandler(ctx, ctx, grantStore, target)
	if err != nil {
		t.Fatal(err)
	}
	cold, err := dialOAuthFixture(t, target, restored)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range []*sdk.ClientSession{serving, cold} {
		tools, err := session.ListTools(ctx, nil)
		if err != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != toolName {
			t.Fatalf("session could not use the admitted grant: %v", err)
		}
	}
}

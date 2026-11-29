package mcp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/go-sdk/auth"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func TestOAuthCodeExchangePublishesTheIssuedGrant(t *testing.T) {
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
		toolName           = "read-fixture"
	)
	ctx := t.Context()
	attempt, finish := context.WithCancel(ctx)
	defer finish()
	flow, err := newOAuthFlow(attempt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := flow.close(ctx); err != nil {
			t.Error(err)
		}
	})
	var exchanges atomic.Int32
	server := sdk.NewServer(&sdk.Implementation{Name: "oauth-resource-fixture", Version: "1"}, nil)
	sdk.AddTool(server, &sdk.Tool{Name: toolName}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
		return &sdk.CallToolResult{}, nil, nil
	})
	mcpEndpoint := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := "http://" + r.Host
		w.Header().Set("Content-Type", "application/json")
		var err error
		switch r.URL.Path {
		case resourcePath:
			if r.Header.Get("Authorization") == "Bearer "+access {
				mcpEndpoint.ServeHTTP(w, r)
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
	stores, err := persistencefixture.Open(t, ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := stores.ExecContext(ctx, `INSERT INTO mcp_sources(origin,name) VALUES(?,?)`, string(mcpserver.OriginUser), target.Name.String()); err != nil {
		t.Fatal(err)
	}
	grantStore := stores.MCPAuthorization()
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
	handler, err := newOAuthHandler(attempt, ctx, flow.redirectURI, fetch, grantStore, target)
	if err != nil {
		t.Fatal(err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "oauth-client-fixture", Version: "1"}, nil)
	session, err := client.Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint: endpoint, OAuthHandler: authorizationChallenge{oauth: handler, interactive: true},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	finish()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != toolName {
		t.Fatalf("connected session lost the token source: %v", err)
	}
	payload, binding, found, err := grantStore.LoadOAuthSession(ctx, target)
	if err != nil || !found || binding == "" || exchanges.Load() != 1 {
		t.Fatalf("issued grant was not published: found=%t exchanges=%d err=%v", found, exchanges.Load(), err)
	}
	_, token, err := decodeOAuthSession(payload)
	if err != nil || token.AccessToken != access || token.RefreshToken != refresh {
		t.Fatalf("published grant did not match the issuer: %v", err)
	}
}

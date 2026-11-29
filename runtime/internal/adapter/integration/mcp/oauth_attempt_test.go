package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func TestClosedOAuthAttemptCannotAuthorizeAReusedConnection(t *testing.T) {
	const resourcePath = "/mcp"
	const metadataPath = "/metadata"
	var authorizationRequests atomic.Int32
	resource := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path != resourcePath {
			authorizationRequests.Add(1)
			http.NotFound(w, request)
			return
		}
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="http://`+request.Host+metadataPath+`"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(resource.Close)
	endpoint := resource.URL + resourcePath
	target := mcpserver.OAuthTarget{Source: mcpserver.UserSource(), Name: testsupport.ServerName("remote"), URL: endpoint}
	attempt, finish := context.WithCancel(t.Context())
	defer finish()
	flow, err := newOAuthFlow(attempt)
	if err != nil {
		t.Fatal(err)
	}
	handler, setupErr := newOAuthHandler(attempt, t.Context(), flow.redirectURI, flow.fetch, nil, target)
	finish()
	if err := errors.Join(setupErr, flow.close(attempt)); err != nil {
		t.Fatal(err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "oauth-attempt-fixture", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint: endpoint, OAuthHandler: authorizationChallenge{oauth: handler, interactive: true},
	}, nil)
	if err == nil {
		_ = session.Close()
		t.Fatal("authorization refusal appeared successful")
	}
	if !errors.Is(err, mcpserver.ErrAuthorizationRequired) || authorizationRequests.Load() != 0 {
		t.Fatalf("closed authorization attempt continued: issuer requests=%d err=%v", authorizationRequests.Load(), err)
	}
}

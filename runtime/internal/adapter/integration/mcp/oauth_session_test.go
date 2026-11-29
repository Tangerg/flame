package mcp

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/go-sdk/auth"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"golang.org/x/oauth2"
)

func TestResourceRefusalPreservesOAuthGrant(t *testing.T) {
	for _, test := range []struct {
		name, challenge string
		status          int
	}{
		{"expired access", `Bearer error="invalid_token"`, http.StatusUnauthorized},
		{"additional scope", `Bearer error="insufficient_scope", scope="tools.write"`, http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			const access = "resource-access-fixture"
			var authenticated atomic.Int32
			resource := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if request.Header.Get("Authorization") == "Bearer "+access {
					authenticated.Add(1)
				}
				w.Header().Set("WWW-Authenticate", test.challenge)
				w.WriteHeader(test.status)
			}))
			t.Cleanup(resource.Close)
			target := mcpserver.OAuthTarget{Source: mcpserver.UserSource(), Name: testsupport.ServerName("remote"), URL: resource.URL}
			token := &oauth2.Token{AccessToken: access, RefreshToken: "resource-refresh-fixture"}
			handler, store := restoredSessionFixture(t, target, resource.URL+"/token", token)
			client := sdk.NewClient(&sdk.Implementation{Name: "oauth-fixture", Version: "1"}, nil)
			session, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
				Endpoint: resource.URL, OAuthHandler: authorizationChallenge{oauth: handler, interactive: true},
			}, nil)
			if err == nil {
				_ = session.Close()
				t.Fatal("resource refusal appeared successful")
			}
			if errors.Is(err, mcpserver.ErrAuthorizationRequired) != (test.status == http.StatusUnauthorized) {
				t.Fatalf("challenge classification: %v", err)
			}
			payload, _, found, err := store.LoadOAuthSession(t.Context(), target)
			if err != nil || !found || authenticated.Load() == 0 {
				t.Fatalf("resource refusal lost the stored grant: found=%t authenticated=%d err=%v", found, authenticated.Load(), err)
			}
			_, saved, err := decodeOAuthSession(payload)
			if err != nil || saved.RefreshToken != token.RefreshToken {
				t.Fatalf("resource refusal changed the refresh token: %v", err)
			}
		})
	}
}

func TestRefreshGatewayFailurePreservesOAuthGrant(t *testing.T) {
	const originalRefresh = "gateway-refresh-fixture"
	const replacementRefresh = "rotated-refresh-fixture"
	var requests atomic.Int32
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if err := request.ParseForm(); err != nil || request.PostForm.Get("refresh_token") != originalRefresh {
			t.Error("refresh did not use the original grant")
		}
		if requests.Add(1) == 1 {
			http.Error(w, "gateway denied this request", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"access_token":"replacement-fixture","refresh_token":"`+replacementRefresh+`","expires_in":3600}`)
	}))
	t.Cleanup(issuer.Close)
	target := mcpserver.OAuthTarget{Source: mcpserver.UserSource(), Name: testsupport.ServerName("remote"), URL: issuer.URL + "/mcp"}
	token := &oauth2.Token{AccessToken: "expired", RefreshToken: originalRefresh, Expiry: time.Unix(1, 0)}
	handler, store := restoredSessionFixture(t, target, issuer.URL+"/token", token)
	source, err := handler.TokenSource(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Token(); err == nil || errors.Is(err, mcpserver.ErrAuthorizationRequired) {
		t.Fatalf("gateway failure settled the credential: %v", err)
	}
	saveErr := errors.New("fixture persistence unavailable")
	store.saveErr = saveErr
	if delivered, err := source.Token(); delivered != nil || !errors.Is(err, saveErr) {
		t.Fatalf("refresh reached a caller before persistence: delivered=%t err=%v", delivered != nil, err)
	}
	store.saveErr = nil
	updated, err := source.Token()
	if err != nil || updated.RefreshToken != replacementRefresh || requests.Load() != 2 {
		t.Fatalf("original grant could not refresh after recovery: requests=%d err=%v", requests.Load(), err)
	}
	payload, _, found, err := store.LoadOAuthSession(t.Context(), target)
	if err != nil || !found {
		t.Fatalf("refreshed grant was not saved: %t, %v", found, err)
	}
	_, saved, err := decodeOAuthSession(payload)
	if err != nil || saved.RefreshToken != replacementRefresh {
		t.Fatalf("rotation was not persisted: %v", err)
	}
}

func TestTokenIssuerRejectionRetiresOAuthGrant(t *testing.T) {
	var requests atomic.Int32
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
	}))
	t.Cleanup(issuer.Close)
	target := mcpserver.OAuthTarget{Source: mcpserver.UserSource(), Name: testsupport.ServerName("remote"), URL: issuer.URL + "/mcp"}
	token := &oauth2.Token{AccessToken: "expired", RefreshToken: "retired-refresh-fixture", Expiry: time.Unix(1, 0)}
	handler, store := restoredSessionFixture(t, target, issuer.URL+"/token", token)
	source, err := handler.TokenSource(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := source.Token(); !errors.Is(err, mcpserver.ErrAuthorizationRequired) {
			t.Fatalf("missing authorization refusal: %v", err)
		}
	}
	if _, _, found, err := store.LoadOAuthSession(t.Context(), target); err != nil || found || requests.Load() != 1 || store.removed != 1 {
		t.Fatalf("issuer refusal did not retire the grant once: found=%t requests=%d removals=%d err=%v", found, requests.Load(), store.removed, err)
	}
}

func restoredSessionFixture(t *testing.T, target mcpserver.OAuthTarget, tokenURL string, token *oauth2.Token) (auth.OAuthHandler, *memoryOAuthStore) {
	t.Helper()
	cfg, _ := oauthSessionFixture(t, token)
	cfg.Endpoint.TokenURL = tokenURL
	cfg.Endpoint.AuthStyle = oauth2.AuthStyleInParams
	payload, err := encodeOAuthSession(cfg, token)
	if err != nil {
		t.Fatal(err)
	}
	store := &memoryOAuthStore{target: target.Fingerprint(), payload: payload, binding: "grant-fixture"}
	handler, err := restoreOAuthHandler(t.Context(), t.Context(), store, target)
	if err != nil {
		t.Fatal(err)
	}
	return handler, store
}

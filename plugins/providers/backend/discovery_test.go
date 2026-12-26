package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/scope/httpguard"

	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
)

func TestListRemoteModelsBlocksCredentialRedirectAcrossOrigins(t *testing.T) {
	var targetHit atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		targetHit.Store(true)
	}))
	t.Cleanup(target.Close)
	source := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-key" || request.Header.Get("x-api-key") != "" {
			t.Error("source request did not carry the provider credential")
		}
		http.Redirect(writer, request, target.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(source.Close)

	endpoints := gateway{http: newModelHTTPClient()}
	connection := modelprovider.Connection{Provider: string(providerAnthropicCompatible), APIKey: "test-key", BaseURL: source.URL}
	profile, to, err := endpoints.admit(connection, connection)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := endpoints.advertisedModels(t.Context(), profile, to); !errors.Is(err, httpguard.ErrOriginNotAllowed) {
		t.Fatalf("ListRemoteModels error = %v, want Scope origin refusal", err)
	}
	if targetHit.Load() {
		t.Fatal("cross-origin model probe redirect reached the target")
	}
}

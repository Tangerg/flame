package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
)

func TestAuthorizationUsesTheAdmittedRecipient(t *testing.T) {
	var contacts atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		contacts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(upstream.Close)

	original := mcpserver.Server{
		Name: testsupport.ServerName("recipient-fixture"), Enabled: true, HandshakeMS: 5000,
		Connection: mcpserver.HTTPConnection{URL: upstream.URL + "/original"},
	}
	current := original.Clone()
	stores, err := persistencefixture.Open(t, t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	owner, err := newConnections(t.Context(), t.Context(), stores.MCPAuthorization())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.shutdown(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	recipient, eligible := original.OAuthTarget()
	if !eligible {
		t.Fatal("the original recipient is not OAuth eligible")
	}
	published := make(chan struct{})
	result := make(chan error, 1)
	err = owner.beginAuthorize(t.Context(), original.Name, mcpapp.AuthorizationGrant{Recipient: recipient.Fingerprint()}, func(context.Context, mcpserver.Name) (*launch, error) {
		return &launch{server: current}, nil
	}, published, func(err error) { result <- err })
	if err != nil {
		t.Fatal(err)
	}
	current.Connection = mcpserver.HTTPConnection{URL: upstream.URL + "/replacement"}
	close(published)
	select {
	case err = <-result:
	case <-t.Context().Done():
		t.Fatal("no authorization result")
	}
	if contacts.Load() != 0 {
		t.Fatalf("authorization contacted a replacement recipient: %v", err)
	}
	if !errors.Is(err, mcpserver.ErrOAuthSessionSuperseded) {
		t.Fatalf("replaced recipient returned %v", err)
	}
}

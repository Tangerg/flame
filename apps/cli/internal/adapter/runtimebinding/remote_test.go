package runtimebinding

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
)

func TestRemoteConnectionRecoversLostDeletionAcknowledgement(t *testing.T) {
	configureIntegrationRuntime(t)
	workspace := t.TempDir()
	endpoint := runtimefixture.StartService(t, workspace, os.Environ())
	target, err := url.Parse(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	var deletes atomic.Int32
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.Header.Get("X-Method") == "sessions.delete" && deletes.Add(1) == 1 {
			_ = response.Body.Close()
			panic(http.ErrAbortHandler)
		}
		return nil
	}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	owner := NewOwner(Config{ClientVersion: "test"})
	t.Cleanup(func() {
		if err := owner.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
	})
	connection, err := owner.Connection(t.Context(), settings.Runtime{Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	created, err := connection.CreateSession(t.Context(), conversation.CreateSession{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := mutation.NewReplayPolicy(connection.Profile().IdempotencyLimits(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store := workbench.OpenMemory()
	t.Cleanup(func() { _ = store.Close() })
	result, err := session.Delete(t.Context(), connection, store, created.ID, policy)
	if err != nil || result.LocalCleanupError != nil {
		t.Fatalf("delete after lost reply = %+v, %v", result, err)
	}
	if deletes.Load() != 1 {
		t.Fatalf("sent %d deletions, want one", deletes.Load())
	}
	if _, ok := store.PendingSessionDeletion(created.ID); ok {
		t.Fatal("confirmed deletion is still in the workbench")
	}
	if _, err := connection.GetSession(t.Context(), created.ID); !errors.Is(err, conversation.ErrSessionNotFound) {
		t.Fatalf("session after deletion = %v", err)
	}
}

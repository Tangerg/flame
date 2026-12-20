package runtimebinding

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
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
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestRemoteConnectionRecoversLostDeletionAcknowledgement(t *testing.T) {
	configureIntegrationRuntime(t)
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	target, err := url.Parse(remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	var deletes, lookups atomic.Int32
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.Header.Get("X-Method") == "commands.get" {
			lookups.Add(1)
		}
		if response.Request.Header.Get("X-Method") == "sessions.delete" && deletes.Add(1) == 1 {
			_ = response.Body.Close()
			panic(http.ErrAbortHandler)
		}
		return nil
	}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	remote.Endpoint = server.URL
	connection := connectTestRuntime(t, remote)
	created, err := connection.CreateSession(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := mutation.NewReplayPolicy(connection.Discovery().ServerCapabilities, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store := openTestWorkbench(t, t.TempDir())
	result, err := session.Delete(t.Context(), connection, store, created, policy)
	if err != nil || result.LocalCleanupError != nil {
		t.Fatalf("delete after lost reply = %+v, %v", result, err)
	}
	if deletes.Load() != 1 || lookups.Load() != 1 {
		t.Fatalf("lost response sent %d writes and %d lookups, want one of each", deletes.Load(), lookups.Load())
	}
	if _, ok := store.PendingSessionDeletion(created.ID); ok {
		t.Fatal("confirmed deletion is still in the workbench")
	}
	if _, err := connection.GetSession(t.Context(), created.ID); !errors.Is(err, conversation.ErrNotFound) {
		t.Fatalf("session after deletion = %v", err)
	}
}

func TestRemoteHistoryRejectsRepeatedContinuation(t *testing.T) {
	configureIntegrationRuntime(t)
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	target, err := url.Parse(remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.Header.Get("X-Method")
		if method != "runs.list" && method != "items.list" {
			proxy.ServeHTTP(w, r)
			return
		}
		var call struct {
			ID jsontext.Value `json:"id"`
		}
		if err := json.UnmarshalRead(r.Body, &call); err != nil {
			t.Error(err)
			return
		}
		var cursor string
		switch requests.Add(1) {
		case 1, 3:
			cursor = "page-A"
		case 2:
			cursor = "page-B"
		}
		var result any = protocol.NewPageWithCursor([]protocol.Run{}, cursor)
		if method == "items.list" {
			result = protocol.NewPageWithCursor([]protocol.Item{}, cursor)
		}
		w.Header().Set("Flame-Revision", protocol.Version)
		w.Header().Set("Flame-Scope", r.Header.Get("Flame-Scope"))
		w.Header().Set("Content-Type", "application/json")
		if err := json.MarshalWrite(w, struct {
			Version string         `json:"jsonrpc"`
			ID      jsontext.Value `json:"id"`
			Result  any            `json:"result"`
		}{"2.0", call.ID, result}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	remote.Endpoint = server.URL
	connection := connectTestRuntime(t, remote)
	created, err := connection.CreateSession(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = connection.ReadSessionRuns(t.Context(), created.ID)
	if !errors.Is(err, conversation.ErrIncompatibleRuntime) || requests.Load() != 3 {
		t.Errorf("run history after %d pages: %v", requests.Load(), err)
	}
	requests.Store(0)
	var readErr error
	for _, err := range connection.RecentAssistantReplies(t.Context(), created.Key()) {
		readErr = err
	}
	if !errors.Is(readErr, conversation.ErrIncompatibleRuntime) || requests.Load() != 3 {
		t.Errorf("item history after %d pages: %v", requests.Load(), readErr)
	}
}

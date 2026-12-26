package runtimebinding

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/localstate"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func configureIntegrationRuntime(t *testing.T) {
	t.Helper()
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	t.Setenv("FLAME_APIKEY", "test-key")
}

func openIntegrationRuntime(t *testing.T, workspace string) *Connection {
	t.Helper()
	return connectTestRuntime(t, runtimefixture.StartService(t, workspace, os.Environ()).RemoteConfig)
}

func connectTestRuntime(t *testing.T, remote runtimeclient.RemoteConfig) *Connection {
	t.Helper()
	owner := NewOwner(Config{RemoteToken: remote.Token, OpenJournal: localstate.Root(t.TempDir()).OpenJournal})
	runtime, err := owner.Connection(t.Context(), settings.Runtime{Endpoint: remote.Endpoint})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	return runtime
}

func testStartRequest(t *testing.T, connection *Connection, sessionID, text string) authoring.StartRun {
	t.Helper()
	target, err := connection.PrepareStart(t.Context(), authoring.Destination{SessionID: sessionID})
	if err != nil {
		t.Fatal(err)
	}
	return authoring.StartRun{Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: text}}}
}

func startTestRun(t *testing.T, ctx context.Context, connection *Connection, request authoring.StartRun) (rootRunID string) {
	t.Helper()
	admitted, err := connection.StartRun(request).Begin(ctx, connection.NewCommand())
	if err != nil {
		t.Fatalf("start run: %v (context cause: %v)", err, context.Cause(ctx))
	}
	return admitted.RootRunID
}

type breakage int

const (
	intact breakage = iota
	// requestLost never reaches the Runtime.
	requestLost
	// replyLost has been carried out.
	replyLost
)

// breakConnection puts a connection in front of the Runtime that breaks at the
// requests the test picks.
func breakConnection(t *testing.T, endpoint string, at func(*http.Request) breakage) string {
	t.Helper()
	target, err := url.Parse(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch at(request) {
		case intact:
			proxy.ServeHTTP(w, request)
			return
		case replyLost:
			proxy.ServeHTTP(httptest.NewRecorder(), request)
		}
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func loseReplies(t *testing.T, endpoint string, lost func(*http.Request) bool) string {
	t.Helper()
	return breakConnection(t, endpoint, func(request *http.Request) breakage {
		if lost(request) {
			return replyLost
		}
		return intact
	})
}

func awaitRunBoundary(t *testing.T, ctx context.Context, c *Connection, sessionID, runID string) conversation.SessionSnapshot {
	t.Helper()
	follower := runworkflow.Follow{Source: c, SessionID: sessionID, RootRunID: runID, Update: func(conversation.SessionUpdate) error { return nil }}
	snapshot, err := follower.UntilBoundary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func openTestWorkbench(t *testing.T, directory string) *workbench.Store {
	t.Helper()
	store, err := localstate.Root(directory).OpenWorkbench(settings.Runtime{Endpoint: "http://127.0.0.1:1"}, "workbench-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

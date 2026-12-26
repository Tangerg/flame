package bootstrap

import (
	"context"
	"database/sql/driver"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	modernsqlite "modernc.org/sqlite"
)

func TestAcceptedMCPDisableSurvivesCallerCancellation(t *testing.T) {
	waiting, resume := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(resume) })
	defer release()
	if err := modernsqlite.RegisterScalarFunction("test_mcp_directory_acknowledgement", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			close(waiting)
			<-resume
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}

	detached := make(chan struct{})
	noteDetach := sync.OnceFunc(func() { close(detached) })
	handler := poMCPRemoteHandler(t, "record")
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodDelete {
			noteDetach()
		}
		handler.ServeHTTP(w, req)
	}))
	t.Cleanup(remote.Close)
	cfg := testRuntimeConfig(t)
	runtime := poMCPOpen(t, cfg)
	installExternalConnector(runtime)
	serverName := runtime.createUserServer(protocol.MCPServerDraft{
		Name: "disable-after-commit", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote.URL},
		HandshakeMS: 5000,
	}, fixtureCommandKey("create-before-disable"))
	runtime.awaitTools(serverName, toolCount(1))
	questionCrashDatabase(t, cfg.stores.DataDirectory, `CREATE TRIGGER pause_mcp_directory_acknowledgement
		BEFORE UPDATE OF payload ON idempotency_records
		WHEN OLD.key = '`+fixtureCommandKey("disable-once")+`'
		BEGIN SELECT test_mcp_directory_acknowledgement(); END`)

	request := protocol.UpdateMCPServerRequest{MCPServerTarget: runtime.serverTarget(serverName), Enabled: new(false)}
	options := protocol.CommandOptions{
		IdempotencyKey: fixtureCommandKey("disable-once")}
	callCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan protocol.OperationResult, 1)
	go func() { done <- runtime.Endpoint().Invoke(callCtx, delivery.MCPServersUpdate, request, options) }()
	select {
	case <-waiting:
	case result := <-done:
		t.Fatalf("disable finished before directory acknowledgement: %+v", result)
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("disable did not reach directory acknowledgement")
	}
	assertWithdrawn := func() {
		t.Helper()
		ctx, stop := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
		defer stop()
		if tools, err := runtime.api.toolsFrom(ctx, serverName); err != nil || len(tools) != 0 {
			t.Errorf("disabled server still advertises tools: %+v, %v", tools, err)
		}
	}
	// The paused receipt transaction holds the SQLite connection needed by
	// tools.list. Observe the live session at its peer during that interval.
	select {
	case <-detached:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("accepted disable did not detach the server before acknowledgement")
	}
	cancel()
	release()
	select {
	case <-done:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("committed disable did not settle")
	}

	recorded := runtime.Endpoint().Invoke(t.Context(), delivery.MCPServersUpdate, request, options)
	saved, ok := recorded.Value.(*protocol.MCPServer)
	if recorded.Failure != nil || !ok || saved.Name != serverName || saved.Enabled || saved.Version == request.Version || saved.State != protocol.MCPServerDisabled {
		t.Fatalf("replayed disable = %+v, %v", recorded.Value, recorded.Failure)
	}
	servers, err := runtime.api.query[*protocol.Page[protocol.MCPServer]](t.Context(), "mcp.servers", protocol.ListMCPServersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(servers.Data, func(server protocol.MCPServer) bool {
		return server.Name == serverName && server.State == protocol.MCPServerDisabled
	}) {
		t.Fatalf("disabled server missing from current directory: %+v", servers.Data)
	}
	assertWithdrawn()
}

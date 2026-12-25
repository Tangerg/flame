package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestWaitingRunDistinguishesMCPVisibilityFromSourceWithdrawal(t *testing.T) {
	const (
		tool      = "waiting_catalog_probe"
		nextInput = "Open a new Run with the current MCP catalog."
	)
	type sourceChange uint8
	const (
		hideTool sourceChange = iota
		withdrawSource
		changeEndpoint
		updateConnector
	)
	cases := []struct {
		name   string
		origin protocol.MCPOrigin
		change sourceChange
	}{
		{name: "hide_user_tool", origin: protocol.MCPOriginUser, change: hideTool},
		{name: "hide_installed_tool", origin: protocol.MCPOriginInstallation, change: hideTool},
		{name: "withdraw_user_source", origin: protocol.MCPOriginUser, change: withdrawSource},
		{name: "withdraw_installed_source", origin: protocol.MCPOriginInstallation, change: withdrawSource},
		{name: "retarget_user_source_to_unavailable_endpoint", origin: protocol.MCPOriginUser, change: changeEndpoint},
		{name: "update_user_source_connector", origin: protocol.MCPOriginUser, change: updateConnector},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
				if len(request.Tools) == 0 {
					return completedTextResponse("MCP Tool capture"), nil
				}
				catalog, err := deferredCatalogOf(request)
				if err != nil {
					return nil, err
				}
				fresh := slices.ContainsFunc(request.Messages, func(message chat.Message) bool {
					return message.Role == chat.RoleUser && message.Text() == nextInput
				})
				want := !fresh || tc.change == updateConnector
				if visible := strings.Contains(catalog, tool); visible != want {
					return nil, fmt.Errorf("MCP tool visibility for new Run=%t was %t, want %t", fresh, visible, want)
				}
				if fresh || toolResultNamed(request, string(builtin.AskUser)) != nil {
					return completedTextResponse("Observed the admitted catalog."), nil
				}
				return toolCallResponse(chat.ToolCall{
					ID: "ask-before-mcp-change", Name: string(builtin.AskUser),
					Arguments: `{"questions":[{"question":"Continue with this catalog?"}]}`,
				}), nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			cfg := testRuntimeConfig(t)
			cfg.modelProviders = testChatResolver(model)
			r := poMCPOpen(t, cfg)
			const serverName = "waiting-catalog-source"
			var server, installation string
			var connector *installedFixture
			if tc.origin == protocol.MCPOriginUser {
				remote := poMCPRemote(t, tool)
				connector = installExternalConnector(r)
				server = r.createUserServer(protocol.MCPServerDraft{
					Name:        serverName,
					Enabled:     true,
					Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote},
					HandshakeMS: 5000,
				}, fixtureCommandKey("register-mcp-source"))
			} else {
				pkg := poMCPPackage(t, echoPackage(t, echoBackend(t, serverName, tool)))
				authorPluginPackage(t, pkg)
				installed := poMCPActivate(r, pkg)
				installation = installed.ID
				server = installedServerKey(installation, serverName)
			}
			toolDiscovered := func(tools []protocol.MCPTool) bool {
				return len(tools) == 1 && tools[0].Exposure.Available && tools[0].Name == tool
			}
			listedTool := r.poMCPTools(&server, toolDiscovered)[0]
			ctx := t.Context()
			session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "MCP Tool capture"}})
			if err != nil {
				t.Fatal(err)
			}
			start := func(text string) string {
				t.Helper()
				started, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: text}}, nil)
				if err != nil {
					t.Fatal(err)
				}
				awaitBoundary(t, events, text)
				return started.RunID
			}
			original := start("Ask before the MCP catalog changes.")
			interrupts, err := r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: original})
			if err != nil || len(interrupts.Data) != 1 {
				t.Fatalf("Run did not park with its original catalog: %+v, %v", interrupts, err)
			}
			question := interrupts.Data[0]
			switch tc.change {
			case withdrawSource:
				if tc.origin == protocol.MCPOriginUser {
					r.must(delivery.MCPServersDelete, r.serverTarget(server), fixtureCommandKey("withdraw-user-source"))
				} else {
					r.must(delivery.PluginsSetEnablement, r.enablement(installation, false), "withdraw-installation-source")
				}
			case changeEndpoint:
				offline := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusServiceUnavailable)
				}))
				t.Cleanup(offline.Close)
				r.must(delivery.MCPServersUpdate, protocol.UpdateMCPServerRequest{
					MCPServerTarget: r.serverTarget(server),
					Connection:      &protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: offline.URL},
				}, fixtureCommandKey("retarget-user-source"))
			case updateConnector:
				updateExternalConnector(r, connector)
			case hideTool:
				r.must(delivery.MCPToolsSetExposure, protocol.SetMCPToolExposureRequest{ServerID: server, ToolID: listedTool.ID, Version: listedTool.Exposure.Version, Enabled: false}, fixtureCommandKey("hide-tool"))
			}
			r = reopenPluginRuntime(t, r, &cfg)
			if tc.change == changeEndpoint {
				waitForMCPDialFailure(t, ctx, r, server)
			}
			requireCompleted := func(runID string) {
				t.Helper()
				result, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, runID))
				if err != nil || result.Run.Outcome == nil || result.Run.Outcome.Kind != runoutcome.Completed {
					t.Fatalf("Run %s did not complete: %+v, %v", runID, result, err)
				}
			}
			if tc.change == hideTool || tc.change == updateConnector {
				r.poMCPTools(&server, toolDiscovered)
				_, events, err := r.api.respondObserved(ctx, replyTo(question, "Continue"))
				if err != nil {
					t.Fatalf("resume Run with captured MCP catalog: %v", err)
				}
				awaitBoundary(t, events, "the original Run to finish")
				requireCompleted(original)
			} else {
				result, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, original))
				if err != nil {
					t.Fatal(err)
				}
				if result.Run.Status != protocol.RunStatusFinished {
					waitForRunOutcomeAfter(t, ctx, r.api, original, runoutcome.Lost, r.startWorkers)
					result, err = r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, original))
				}
				if err != nil || result.Run.Outcome == nil || result.Run.Outcome.Kind != runoutcome.Lost || result.Run.Outcome.LossReason != protocol.LossConfigurationChanged {
					t.Fatalf("Run with changed source authority = %+v, %v; want loss %s", result, err, protocol.LossConfigurationChanged)
				}
			}
			requireCompleted(start(nextInput))
		})
	}
}

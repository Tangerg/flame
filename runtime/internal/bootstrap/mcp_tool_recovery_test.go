package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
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
	)
	cases := []struct {
		name   string
		origin protocol.MCPOriginType
		change sourceChange
	}{
		{name: "hide_user_tool", origin: protocol.MCPOriginUser, change: hideTool},
		{name: "hide_installed_tool", origin: protocol.MCPOriginInstallation, change: hideTool},
		{name: "withdraw_user_source", origin: protocol.MCPOriginUser, change: withdrawSource},
		{name: "withdraw_installed_source", origin: protocol.MCPOriginInstallation, change: withdrawSource},
		{name: "retarget_user_source_to_unavailable_endpoint", origin: protocol.MCPOriginUser, change: changeEndpoint},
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
				if visible := strings.Contains(catalog, tool); visible == fresh {
					return nil, fmt.Errorf("MCP tool visibility for new Run=%t was %t, want %t", fresh, visible, !fresh)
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
			cfg := poMCPConfig(t)
			cfg.modelProviders = testChatResolver(model)
			r := poMCPOpen(t, cfg)
			const serverName = "waiting-catalog-source"
			remote := poMCPRemote(t, tool)
			var server protocol.MCPServerID
			if tc.origin == protocol.MCPOriginUser {
				installExternalConnector(r)
				server = r.createUserServer(protocol.MCPServerCandidate{
					Name:             serverName,
					Enabled:          true,
					Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: remote},
					HandshakeTimeout: protocol.MCPHandshakeTimeout{Type: protocol.MCPHandshakeUnbounded},
				}, "register-mcp-source")
			} else {
				pkg := poMCPPackage(t, map[string]string{
					"plugin.json": poMCPManifest,
					"mcp.json":    `{"$schema":"https://agent-plugins.org/schemas/1.0.0/mcp.schema.json","mcpServers":{"` + serverName + `":` + testMCPServerJSON(t, remote) + `}}`,
				})
				authorPluginPackage(t, pkg)
				installed := poMCPActivate(r, pkg)
				server = protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: serverName}
			}
			toolDiscovered := func(tools []protocol.MCPTool) bool {
				return len(tools) == 1 && tools[0].Name == tool
			}
			r.poMCPTools(&server, toolDiscovered)
			ctx := protocolLifecycleContext(t.Context())
			session, err := r.api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "MCP Tool capture"})
			if err != nil {
				t.Fatal(err)
			}
			start := func(text string) string {
				t.Helper()
				started, events, err := r.api.StartRun(ctx, protocol.StartRunRequest{
					SessionID: session.ID,
					Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: text}},
				})
				if err != nil {
					t.Fatal(err)
				}
				waitForRunEvents(t, collectRunEvents(events), text)
				return started.RunID
			}
			original := start("Ask before the MCP catalog changes.")
			interrupts, err := r.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: original})
			if err != nil || len(interrupts.Data) != 1 || len(interrupts.Data[0].Interrupts) != 1 {
				t.Fatalf("Run did not park with its original catalog: %+v, %v", interrupts, err)
			}
			question := interrupts.Data[0].Interrupts[0].ItemID
			switch tc.change {
			case withdrawSource:
				if server.Origin.Type == protocol.MCPOriginUser {
					r.must(delivery.MCPServersDelete, r.userServerTarget(server), "withdraw-user-source")
				} else {
					r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: server.Origin.InstallationID, Enabled: false}, "withdraw-installation-source")
				}
			case changeEndpoint:
				offline := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusServiceUnavailable)
				}))
				t.Cleanup(offline.Close)
				r.must(delivery.MCPServersUpdate, protocol.UpdateMCPServerRequest{
					MCPDirectoryTarget: r.userServerTarget(server),
					Connection:         &protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: offline.URL},
				}, "retarget-user-source")
			case hideTool:
				if err := r.api.SetMCPToolExposure(ctx, protocol.SetMCPToolExposureRequest{Server: server, Name: tool, Disabled: true}); err != nil {
					t.Fatal(err)
				}
			}
			r = reopenPluginRuntime(t, r, &cfg)
			if tc.change == changeEndpoint {
				waitForMCPDialFailure(t, ctx, r, server)
			}
			requireCompleted := func(runID string) {
				t.Helper()
				result, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: runID})
				if err != nil || result.Outcome == nil || result.Outcome.Type != protocol.OutcomeCompleted {
					t.Fatalf("Run %s did not complete: %+v, %v", runID, result, err)
				}
			}
			if tc.change == hideTool {
				r.poMCPTools(&server, toolDiscovered)
				_, events, err := r.api.ResumeRun(ctx, protocol.ResumeRunRequest{
					RunID: original,
					Responses: []protocol.InterruptResponse{{
						ItemID:   question,
						Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Continue"}}},
					}},
				})
				if err != nil {
					t.Fatalf("resume Run with captured MCP catalog: %v", err)
				}
				waitForRunEvents(t, collectRunEvents(events), "the original Run to finish")
				requireCompleted(original)
			} else {
				result, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: original})
				if err != nil {
					t.Fatal(err)
				}
				if result.Status != protocol.RunStatusFinished {
					waitForRunOutcomeAfter(t, ctx, r.api, original, protocol.OutcomeLost, func() {
						workerCtx, cancel := context.WithCancel(t.Context())
						joins := r.host.application.startWorkers(workerCtx)
						t.Cleanup(func() { cancel(); <-joins.recovery })
					})
					result, err = r.api.GetRun(ctx, protocol.GetRunRequest{RunID: original})
				}
				if err != nil || result.Outcome == nil || result.Outcome.Type != protocol.OutcomeLost || result.Outcome.Loss == nil || result.Outcome.Loss.Reason != protocol.LossConfigurationChanged {
					t.Fatalf("Run with changed source authority = %+v, %v; want loss %s", result, err, protocol.LossConfigurationChanged)
				}
			}
			requireCompleted(start(nextInput))
		})
	}
}

//go:build darwin || linux

package bootstrap

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/environment"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/coder/websocket"
)

func TestWorkspaceConsoleReleasesAnOpenTerminalBeforeShutdown(t *testing.T) {
	cfg := testRuntimeConfig(t)
	temp := t.TempDir()
	cfg.environment = environment.With(cfg.environment, "SHELL=/bin/bash", "TMPDIR="+temp)
	if err := os.WriteFile(filepath.Join(cfg.userHome, ".bashrc"), []byte("echo $$ > \"$HOME/terminal.pid\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "workspace-console"))
	r.awaitTool(installed.ID, "workspace_console_read_terminal")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath), Title: "Terminal",
	}}, fixtureCommandKey("open-terminal")).(*protocol.SessionInfo)
	workspace := testWorkspace(t, r.api, session.WorkspaceID)
	const origin = "http://localhost"
	call := installedCapabilityRequests(t, installed, "console")
	request := call("flame.workspace-console/channel.v1", map[string]string{
		"sessionId": session.ID, "project": session.ProjectID, "directory": workspace.Root.HostPath, "surface": "terminal", "origin": origin,
	})
	address := pluginOutput[struct {
		URL string `json:"url"`
	}](r, request, "")
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	socket, _, err := websocket.Dial(ctx, address.URL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}})
	if err != nil {
		t.Fatal(err)
	}
	defer socket.CloseNow()
	if err := socket.Write(ctx, websocket.MessageText, []byte(`{"type":"open","width":80,"height":24}`)); err != nil {
		t.Fatal(err)
	}
	pid := waitPluginPID(t, filepath.Join(cfg.userHome, "terminal.pid"), 0, lifecycleWaitBudget(t))
	r.close()
	assertPluginExited(t, pid, time.Now().Add(lifecycleWaitBudget(t)))
	if files, err := os.ReadDir(temp); err != nil || len(files) > 0 {
		t.Fatalf("terminal left files in its private temp directory: %v, %v", files, err)
	}
}

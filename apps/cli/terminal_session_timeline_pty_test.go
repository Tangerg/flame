package main

import (
	"encoding/json/jsontext"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	runtimeclient "github.com/Tangerg/flame/packages/go-sdk/client"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestProductionTerminalTimelineReadsTheOlderRunsOnDemand(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	const provider, model = "anthropic", "claude-opus-5"
	binary := buildProductionBinary(t)
	environment := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "FLAME_PROVIDER": provider, "FLAME_MODEL": model,
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": "http://127.0.0.1:1", "OTEL_SDK_DISABLED": "true",
		"XDG_CONFIG_HOME": t.TempDir(),
	})
	workspace := t.TempDir()
	endpoint := runtimefixture.StartService(t, workspace, environment)
	client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{Endpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	const sessionID = "ses_timeline"
	createdAt := time.Date(2026, time.July, 7, 10, 0, 0, 0, time.UTC)
	const runCount = 3
	artifact := protocol.SessionArtifact{
		Version: protocol.SessionArtifactVersion,
		Session: protocol.ArtifactSession{
			ID: sessionID, Title: "Long timeline", Provider: provider, Model: model,
			Workspace: protocol.WorkspaceRef{Path: workspace}, CreatedAt: createdAt, UpdatedAt: createdAt.Add(runCount * time.Second),
		},
		Messages: []jsontext.Value{}, ToolResults: []protocol.ArtifactToolResult{},
	}
	for index := range runCount {
		id := fmt.Sprintf("run_timeline_%d", index+1)
		openedAt := createdAt.Add(time.Duration(index) * time.Second)
		closedAt := openedAt.Add(time.Second)
		artifact.Runs = append(artifact.Runs, protocol.ArtifactRun{
			ID: id, SessionID: sessionID, Provider: provider, Model: model,
			Outcome: protocol.ArtifactOutcome{Type: protocol.ArtifactOutcomeCompleted},
			Capabilities: &protocol.RunCapabilities{
				RequiredFeatures: []protocol.RunCapabilityFeature{}, InterruptTypes: []protocol.InterruptType{},
			},
			MessageMark: new(0), CreatedAt: openedAt, FinishedAt: closedAt, UpdatedAt: closedAt,
		})
		artifact.Items = append(artifact.Items, protocol.ArtifactItem{
			ID: fmt.Sprintf("item_timeline_%d", index+1), RunID: id,
			Type: protocol.ItemTypeUserMessage, Status: protocol.ItemStatusCompleted,
			InputOrigin: protocol.UserInputOpening, CreatedAt: openedAt,
			Content: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "A retained request"}},
		})
	}
	artifact.Items[len(artifact.Items)-1].Content[0].Text = strings.Repeat("Recent text ", 100_000)
	discovery, err := client.Discover(t.Context(), protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.ImportSession(t.Context(), protocol.ImportSessionRequest{Artifact: artifact}, protocol.CommandOptions{
		IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace, IdempotencyKey: "timeline-history",
	})
	if err != nil {
		t.Fatal(err)
	}
	recent, err := client.GetSessionSnapshot(t.Context(), protocol.GetSessionSnapshotRequest{SessionID: sessionID}, protocol.CallOptions{})
	if err != nil || recent.BeforeItems == "" || len(recent.Runs) != runCount-1 {
		t.Fatalf("fixture did not exclude the oldest Run from its initial snapshot: %v", err)
	}

	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+endpoint)
	terminal, err := ptytest.Start(t.Context(), ptytest.Config{
		Size: ptytest.Size{Cols: 96, Rows: 28}, Env: environment,
	}, binary, "--mouse=false", "--notifications=false", "--session", sessionID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = terminal.Close() })
	waitForVisibleTerminalText(t, terminal, "Ask flame")
	writeTerminalInput(t, terminal, "/timeline")
	waitForVisibleTerminalText(t, terminal, "Current session timeline", "Run 1 of 3", "Run 3 of 3")
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "that run no longer has retained transcript output")
	quitInteractiveSession(t, terminal)
}

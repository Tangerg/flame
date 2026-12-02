package main

import (
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	runtimeclient "github.com/Tangerg/flame/packages/go-sdk/client"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestProductionTerminalUsesHistoryOutsideTheSessionWindow(t *testing.T) {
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
	const firstRequest = "A question from the oldest run"
	const firstAnswer = "The saved answer from the oldest run"
	const middleRequest = "The question that started a long run"
	const latestRequest = "The newest request"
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
		id := fmt.Sprintf("run_%d_timeline", index+1)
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
		request := latestRequest
		switch index {
		case 0:
			request = firstRequest
		case 1:
			request = middleRequest
		}
		artifact.Items = append(artifact.Items, protocol.ArtifactItem{
			ID: fmt.Sprintf("item_timeline_%d", index+1), RunID: id,
			Type: protocol.ItemTypeUserMessage, Status: protocol.ItemStatusCompleted,
			InputOrigin: protocol.UserInputOpening, CreatedAt: openedAt,
			Content: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: request}},
		})
		if index == 0 {
			artifact.Items = append(artifact.Items, protocol.ArtifactItem{
				ID: "item_timeline_first_answer", RunID: id, Type: protocol.ItemTypeAgentMessage,
				Status: protocol.ItemStatusCompleted, Phase: protocol.MessagePhaseFinalAnswer, CreatedAt: closedAt,
				Content: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: firstAnswer}},
			})
		}
		if index == 1 {
			for update := range 205 {
				artifact.Items = append(artifact.Items, protocol.ArtifactItem{
					ID: fmt.Sprintf("item_timeline_update_%d", update), RunID: id, Type: protocol.ItemTypeReasoning,
					Status:    protocol.ItemStatusCompleted,
					CreatedAt: openedAt.Add(time.Duration(update+1) * time.Millisecond),
					Text:      fmt.Sprintf("Progress update %d", update+1),
				})
			}
		}
	}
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
	if slices.ContainsFunc(recent.Items, func(item protocol.Item) bool { return item.ID == "item_timeline_2" }) ||
		!slices.ContainsFunc(recent.Items, func(item protocol.Item) bool { return item.RunID == "run_2_timeline" }) {
		t.Fatal("expected the middle Run to span the snapshot boundary")
	}

	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+endpoint)
	terminal, err := ptytest.Start(t.Context(), ptytest.Config{
		Size: ptytest.Size{Cols: 96, Rows: 28}, Env: environment,
	}, binary, "--mouse=false", "--notifications=false", "--session", sessionID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = terminal.Close() })
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	writeTerminalInput(t, terminal, "/timeline\r")
	waitForVisibleTerminalText(t, terminal, "Current session timeline", "Run 1 of 3", "Run 3 of 3")
	writeTerminalInput(t, terminal, "run_1_")
	waitForVisibleTerminalText(t, terminal, "Run 1 of 3", "1/3")
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Reader", firstRequest, firstAnswer)
	writeTerminalInput(t, terminal, "\x1b")
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	writeTerminalInput(t, terminal, "/timeline\r")
	waitForVisibleTerminalText(t, terminal, "Current session timeline", "Run 2 of 3")
	writeTerminalInput(t, terminal, "run_2_")
	waitForVisibleTerminalText(t, terminal, "Run 2 of 3", "1/3")
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Reader", middleRequest)
	writeTerminalInput(t, terminal, "\x1b")
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	writeTerminalInput(t, terminal, "/feedback {\"rating\":\"positive\"}\r")
	waitForVisibleTerminalText(t, terminal, "feedback recorded")
	trajectory, err := client.ExportTrajectory(t.Context(), protocol.ExportTrajectoryRequest{SessionID: sessionID}, protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if notes := trajectory.Trajectory.Annotations; len(notes) != 1 || notes[0].ItemID != "item_timeline_first_answer" || notes[0].RunID != "run_1_timeline" {
		t.Fatalf("feedback did not reach the saved reply: %+v", notes)
	}
	writeTerminalInput(t, terminal, "/copy-last\r")
	waitForVisibleTerminalText(t, terminal, "copied the last assistant response")
	quitInteractiveSession(t, terminal)
	var channel clipboard.Channel
	copyAnswer, err := channel.Copy(clipboard.System, firstAnswer)
	if err != nil {
		t.Fatal(err)
	}
	ptytest.RequireContains(t, terminal.Transcript().Bytes(), copyAnswer)
}

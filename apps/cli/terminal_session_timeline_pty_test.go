package main

import (
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/builtin"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestProductionTerminalUsesHistoryOutsideTheSessionWindow(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	const provider, model = "anthropic", "claude-opus-5"
	binary := standaloneBinary(t)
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
	const evidenceLabel = "Saved evidence"
	const transparentPixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	const latestRequest = "The newest request"
	const spawnItem = "item_timeline_spawn"
	const childID = "run_z_timeline_child"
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
			Outcome: protocol.ArtifactOutcome{Type: runoutcome.Completed},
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
		content := []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: request}}
		if index == 1 {
			pixel := protocol.InputBlock{Type: protocol.ContentBlockImage, Mime: "image/png", Data: transparentPixel}
			content = append(content, pixel, protocol.InputBlock{Type: protocol.ContentBlockReference, Label: evidenceLabel, Text: "Captured excerpt."}, pixel)
		}
		artifact.Items = append(artifact.Items, protocol.ArtifactItem{
			ItemFields: protocol.ItemFields{
				ID: fmt.Sprintf("item_timeline_%d", index+1), RunID: id,
				Type: protocol.ItemTypeUserMessage, Status: protocol.ItemStatusCompleted,
				InputOrigin: protocol.UserInputOpening, CreatedAt: openedAt, Input: content,
			},
		})
		if index == 0 {
			artifact.Runs[0].Capabilities.RequiredFeatures = []protocol.RunCapabilityFeature{protocol.RunCapabilityFeatureChildRuns}
			artifact.Items = append(artifact.Items, protocol.ArtifactItem{
				ItemFields: protocol.ItemFields{
					ID: spawnItem, RunID: id, Type: protocol.ItemTypeToolCall,
					Status: protocol.ItemStatusCompleted, StartedAt: openedAt, FinishedAt: closedAt,
					DurationMillis: new(closedAt.Sub(openedAt).Milliseconds()), SafetyClass: protocol.SafetyClassSafe,
				},
				Tool: &protocol.RecordedToolInvocation{Name: string(builtin.DelegateTask), Arguments: map[string]any{}, Result: jsontext.Value(`"Finished"`)},
			})
			artifact.Items = append(artifact.Items, protocol.ArtifactItem{
				ItemFields: protocol.ItemFields{
					ID: "item_timeline_first_answer", RunID: id, Type: protocol.ItemTypeAgentMessage,
					Status: protocol.ItemStatusCompleted, Phase: protocol.MessagePhaseFinalAnswer, CreatedAt: closedAt,
					Content: []protocol.ContentBlock{{InputBlock: protocol.InputBlock{Type: protocol.ContentBlockText, Text: firstAnswer}}},
				},
			})
		}
		if index == 1 {
			for update := range 205 {
				artifact.Items = append(artifact.Items, protocol.ArtifactItem{
					ItemFields: protocol.ItemFields{
						ID: fmt.Sprintf("item_timeline_update_%d", update), RunID: id, Type: protocol.ItemTypeReasoning,
						Status:    protocol.ItemStatusCompleted,
						CreatedAt: openedAt.Add(time.Duration(update+1) * time.Millisecond),
						Text:      fmt.Sprintf("Progress update %d", update+1),
					},
				})
			}
		}
	}
	// A child finishing at the root boundary can share the next root's opening timestamp.
	boundary := createdAt.Add(time.Second)
	artifact.Runs = append(artifact.Runs, protocol.ArtifactRun{
		ID: childID, SessionID: sessionID, Provider: provider, Model: model,
		SpawnedByItemID: spawnItem, ParentRunID: artifact.Runs[0].ID, RootRunID: artifact.Runs[0].ID,
		Outcome:   protocol.ArtifactOutcome{Type: runoutcome.Completed},
		CreatedAt: boundary, UpdatedAt: boundary, FinishedAt: boundary,
	})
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
	waitForVisibleTerminalText(t, terminal, "Run 1 of 3", "2/4")
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Reader", firstRequest, firstAnswer)
	writeTerminalInput(t, terminal, "\x1b")
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	writeTerminalInput(t, terminal, "/timeline\r")
	waitForVisibleTerminalText(t, terminal, "Current session timeline", "Run 2 of 3")
	writeTerminalInput(t, terminal, "run_2_")
	waitForVisibleTerminalText(t, terminal, "Run 2 of 3", "1/4")
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Reader", middleRequest)
	writeTerminalInput(t, terminal, "\x1b")
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	writeTerminalInput(t, terminal, "/feedback {\"rating\":\"positive\"}\r")
	waitForVisibleTerminalText(t, terminal, "feedback recorded")
	childRuns := protocol.CallOptions{RequestMeta: protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{
		Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
	}}}
	trajectory, err := client.ExportTrajectory(t.Context(), protocol.ExportTrajectoryRequest{SessionID: sessionID}, childRuns)
	if err != nil {
		t.Fatal(err)
	}
	if notes := trajectory.Trajectory.Annotations; len(notes) != 1 || notes[0].ItemID != "item_timeline_first_answer" || notes[0].RunID != "run_1_timeline" {
		t.Fatalf("feedback did not reach the saved reply: %+v", notes)
	}
	writeTerminalInput(t, terminal, "/copy-last\r")
	waitForVisibleTerminalText(t, terminal, "copied the last assistant response")
	writeTerminalInput(t, terminal, "/rollback run_1_timeline history\r")
	confirmation := waitForVisibleTerminalText(t, terminal, "Rollback permanently")
	if dialog := strings.Join(confirmation.Rows(), "\n"); !strings.Contains(dialog, "2 later root runs") {
		t.Fatalf("rollback did not describe the later roots: %s", dialog)
	}
	writeTerminalInput(t, terminal, "\x1b[B\r")
	waitForVisibleTerminalText(t, terminal, "2 runs removed", "reattach 2 inline images", evidenceLabel)
	remaining, err := client.ListRuns(t.Context(), protocol.ListRunsRequest{SessionID: sessionID, IncludeDescendants: true}, childRuns)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining.Data) != 2 || remaining.Data[0].ID != childID || remaining.Data[1].ID != artifact.Runs[0].ID {
		t.Fatalf("rollback changed the retained Run tree: %+v", remaining.Data)
	}
	quitInteractiveSession(t, terminal)
	var channel clipboard.Channel
	copyAnswer, err := channel.Copy(clipboard.System, firstAnswer)
	if err != nil {
		t.Fatal(err)
	}
	ptytest.RequireContains(t, terminal.Transcript().Bytes(), copyAnswer)
}

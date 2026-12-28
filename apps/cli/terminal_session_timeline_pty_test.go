package main

import (
	"encoding/base64"
	json "encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/builtin"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

const transparentPixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestProductionTerminalUsesHistoryOutsideTheSessionWindow(t *testing.T) {
	requirePTY(t)
	const provider, model = "anthropic", "claude-opus-5"
	resume := make(chan struct{})
	close(resume)
	endpoint := serveAssistantTextBlocks(t, resume)
	environment := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "FLAME_PROVIDER": provider, "FLAME_MODEL": model,
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": endpoint, "OTEL_SDK_DISABLED": "true",
		"XDG_CONFIG_HOME": t.TempDir(),
	})
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, environment)
	client, err := runtimeclient.Connect(t.Context(), remote.RemoteConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	const sessionID = "ses_timeline"
	const firstRequest = "A question from the oldest run"
	const firstAnswer = "The saved answer from the oldest run"
	const middleRequest = "The question that started a long run"
	const evidenceLabel = "Saved evidence"
	const latestRequest = "The newest request"
	const spawnItem = "item_timeline_spawn"
	const childID = "run_z_timeline_child"
	createdAt := time.Date(2026, time.July, 7, 10, 0, 0, 0, time.UTC)
	const runCount = 3
	ctx := t.Context()
	destination, err := client.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: workspace}})
	if err != nil {
		t.Fatal(err)
	}
	// The recorded delegate may be unavailable in today's tool catalog.
	name := string(builtin.DelegateTask)
	tool := protocol.ToolID{Origin: protocol.ToolBuiltin, Name: name, Fingerprint: identity.DigestStrings("builtin/1", "builtIn:"+name).String()}
	pixel, err := base64.StdEncoding.DecodeString(transparentPixel)
	if err != nil {
		t.Fatal(err)
	}
	hash := protocol.ContentDigest(pixel)
	image := protocol.Block{Kind: protocol.BlockImage, Content: &protocol.Content{Ref: hash, SHA256: hash, MediaType: "image/png", Bytes: strconv.Itoa(len(pixel)), Purpose: "attachment"}}
	selection := protocol.SessionModel{Provider: provider, Model: model}
	finished := createdAt.Add(runCount * time.Second)
	artifact := protocol.Archive{Format: protocol.ArchiveFormat, Revision: protocol.Version, ExportedAt: finished,
		Session: protocol.ArchiveSession{ID: sessionID, Title: "Long timeline", Model: &selection, CreatedAt: createdAt, UpdatedAt: finished},
		Blobs:   []protocol.ArchiveBlob{{SHA256: hash, MediaType: "image/png", Bytes: strconv.Itoa(len(pixel)), Data: pixel}},
	}
	outcome := protocol.Outcome{Kind: runoutcome.Completed}
	appendItem := func(id, runID string, kind protocol.ItemKind, created, ended time.Time, body protocol.ItemBody) {
		artifact.Items = append(artifact.Items, protocol.ArchiveItem{ID: id, RunID: runID, Kind: kind, State: protocol.ItemSettled, CreatedAt: created, FinishedAt: ended, Body: body, Ordinal: strconv.Itoa(len(artifact.Items) + 1), Revision: "1"})
	}
	for index, request := range []string{firstRequest, middleRequest, latestRequest} {
		id := fmt.Sprintf("run_%d_timeline", index+1)
		opening := fmt.Sprintf("item_timeline_%d", index+1)
		openedAt := createdAt.Add(time.Duration(index) * time.Second)
		closedAt := openedAt.Add(time.Second)
		artifact.Runs = append(artifact.Runs, protocol.ArchiveRun{ID: id, RootRunID: id, OpeningItemID: opening, Model: selection, Outcome: outcome, MessageMark: "0", StartedAt: openedAt, EndedAt: closedAt})
		blocks := []protocol.Block{{Kind: protocol.BlockText, Text: request}}
		if index == 1 {
			blocks = append(blocks, image, protocol.Block{Kind: protocol.BlockLink, Label: evidenceLabel, URL: "https://example.invalid/evidence"}, image)
		}
		delivery := protocol.Delivery{UserItemID: opening, RootRunID: id, Origin: protocol.DeliveryOpening, Sequence: strconv.Itoa(index + 1), AcceptedAt: openedAt, Disposition: protocol.InputApplied, ResolvedAt: openedAt, Observation: protocol.ObservationNotIncluded}
		artifact.Inputs = append(artifact.Inputs, protocol.InputRecord{Blocks: blocks, Delivery: delivery})
		appendItem(opening, id, protocol.ItemUser, openedAt, openedAt, protocol.ItemBody{Type: protocol.BodyMessage, Delivery: &delivery, Blocks: blocks})
		if index == 0 {
			artifact.Runs[0].RequiredFeatures = []string{protocol.FeatureChildRuns}
			appendItem(spawnItem, id, protocol.ItemTool, openedAt, closedAt, protocol.ItemBody{Type: protocol.BodyTool, Tool: &tool, Target: &name, Arguments: []byte("{}"), ChildIDs: []string{childID}, Effects: []protocol.Effect{}, Result: []protocol.Block{{Kind: protocol.BlockText, Text: "Finished"}}})
			artifact.ToolResults = []protocol.ArchiveResult{{ItemID: spawnItem, Tool: tool, Invocation: []byte(`{"name":"delegate_task","arguments":{},"durationNs":"1000000000"}`), Result: []byte(`"Finished"`)}}
			appendItem("item_timeline_first_answer", id, protocol.ItemAssistant, closedAt, closedAt, protocol.ItemBody{Type: protocol.BodyMessage, Phase: protocol.MessagePhaseFinalAnswer, Blocks: []protocol.Block{{Kind: protocol.BlockText, Text: firstAnswer}}})
		}
		if index == 1 {
			for update := range 205 {
				at := openedAt.Add(time.Duration(update+1) * time.Millisecond)
				appendItem(fmt.Sprintf("item_timeline_update_%d", update), id, protocol.ItemAssistant, at, at, protocol.ItemBody{Type: protocol.BodyMessage, Phase: protocol.MessagePhaseCommentary, Blocks: []protocol.Block{{Kind: protocol.BlockText, Text: fmt.Sprintf("Progress update %d", update+1)}}})
			}
		}
	}
	// A child finishing at the root boundary can share the next root's opening timestamp.
	boundary := createdAt.Add(time.Second)
	artifact.Runs = append(artifact.Runs, protocol.ArchiveRun{ID: childID, SpawnedByItemID: spawnItem, ParentRunID: artifact.Runs[0].ID, RootRunID: artifact.Runs[0].ID, Model: selection, Outcome: outcome, StartedAt: boundary, EndedAt: boundary})
	discovery, err := client.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(artifact)
	if err != nil {
		t.Fatal(err)
	}
	staged, err := client.StageContent(ctx, protocol.Upload{Purpose: "restore", Key: "timeline-restore-stage-attachment", Scope: discovery.Scope, Data: data, MediaType: "application/json"})
	if err != nil {
		t.Fatal(err)
	}
	review, err := client.PreviewRestore(ctx, protocol.PreviewRestoreRequest{Mode: protocol.RestoreCreate, WorkspaceID: destination.ID, Ref: staged.Value.Ref, SHA256: staged.Value.SHA256})
	if err != nil {
		t.Fatal(err)
	}
	imported, err := client.RestoreHistory(ctx, protocol.Confirmation{Preview: review.Preview}, protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: "fixture-command-timeline-history"})
	if err != nil {
		t.Fatal(err)
	}
	recent, err := client.GetSessionSnapshot(t.Context(), protocol.GetSessionSnapshotRequest{SessionID: sessionID})
	if err != nil || recent.Items.NextCursor == "" || slices.ContainsFunc(recent.Items.Data, func(item protocol.Item) bool { return item.RunID == artifact.Runs[0].ID }) {
		t.Fatalf("fixture did not exclude the oldest Run from its initial snapshot: %v", err)
	}
	if slices.ContainsFunc(recent.Items.Data, func(item protocol.Item) bool { return item.ID == "item_timeline_2" }) ||
		!slices.ContainsFunc(recent.Items.Data, func(item protocol.Item) bool { return item.RunID == "run_2_timeline" }) {
		t.Fatal("expected the middle Run to span the snapshot boundary")
	}

	hosted := hostedTestRuntime{remote: remote.RemoteConfig, workspace: workspace}
	link := breakConnection(t, &hosted)
	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+remote.Token)
	terminal := launchTerminalPTY(t, ptytest.Size{Cols: 96, Rows: 28}, environment, "--mouse=false", "--notifications=false", "--session", sessionID)
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	writeTerminalInput(t, terminal, "/timeline\r")
	waitForVisibleTerminalText(t, terminal, "Timeline", firstRequest, middleRequest, "Subagent run_z_timel")
	writeTerminalInput(t, terminal, "oldest")
	waitForVisibleTerminalText(t, terminal, "❯ oldest", "❯ "+firstRequest)
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Saved run", firstRequest, firstAnswer, "r details")
	writeTerminalInput(t, terminal, "\x1b")
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	writeTerminalInput(t, terminal, "/timeline\r")
	waitForVisibleTerminalText(t, terminal, "Timeline", middleRequest)
	writeTerminalInput(t, terminal, "long run")
	waitForVisibleTerminalText(t, terminal, "❯ long run", "❯ "+middleRequest)
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Saved run", middleRequest)
	writeTerminalInput(t, terminal, "\x1b")
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	// Scroll from the live window through the middle of a Run and into
	// the previous one. Each prepend keeps the old first message in view.
	const draft = "keep this draft while reading"
	const top = "\x1b[1;5H"
	writeTerminalInput(t, terminal, draft)
	waitForVisibleTerminalText(t, terminal, draft)
	writeTerminalInput(t, terminal, top)
	size := len(recent.Items.Data)
	waitForVisibleTerminalText(t, terminal, draft, fmt.Sprintf("earlier messages loaded · %d items", size))
	for shown := size; shown < len(artifact.Items); shown += size {
		anchor := artifact.Items[len(artifact.Items)-shown].Body.Blocks[0].Text
		notice := "start of conversation loaded"
		if shown+size < len(artifact.Items) {
			notice = fmt.Sprintf("earlier messages loaded · %d items", shown+size)
		}
		writeTerminalInput(t, terminal, top)
		waitForVisibleTerminalText(t, terminal, draft, anchor, notice)
	}
	writeTerminalInput(t, terminal, "\x1b[5~")
	waitForVisibleTerminalText(t, terminal, draft, middleRequest)
	writeTerminalInput(t, terminal, top)
	waitForVisibleTerminalText(t, terminal, draft, firstRequest, firstAnswer)
	const title = "Renamed while reading"
	renamed, err := client.UpdateSession(ctx, protocol.UpdateSessionRequest{
		SessionID: sessionID, Version: recent.Info.Version, Title: new(title),
	}, protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: "fixture-command-rename-while-reading"})
	if err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, terminal, title, draft, firstRequest, firstAnswer)
	// The replacement watch starts with the latest page. A title saved
	// while it is offline proves the terminal has applied that snapshot.
	watch := link.pause("sessions.watch")
	link.server.CloseClientConnections()
	waitForHeldRequest(t, watch)
	const offlineTitle = "Renamed while offline"
	if _, err := client.UpdateSession(ctx, protocol.UpdateSessionRequest{
		SessionID: sessionID, Version: renamed.Version, Title: new(offlineTitle),
	}, protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: "fixture-command-rename-while-offline"}); err != nil {
		t.Fatal(err)
	}
	close(watch.resume)
	waitForVisibleTerminalText(t, terminal, offlineTitle, draft, firstRequest, firstAnswer)
	writeTerminalInput(t, terminal, "\x1b[1;5F")
	waitForVisibleTerminalText(t, terminal, draft, latestRequest)
	writeTerminalInput(t, terminal, "\x15")
	waitForVisibleTerminalText(t, terminal, "Ask flame", latestRequest)
	writeTerminalInput(t, terminal, "/feedback {\"rating\":\"positive\"}\r")
	waitForVisibleTerminalText(t, terminal, "recorded the feedback")

	trajectory, err := client.ListTrajectory(ctx, protocol.ListTrajectoryRequest{SessionKey: imported.Session.Key(), Kind: "item", ItemID: "item_timeline_first_answer"})
	if err != nil {
		t.Fatal(err)
	}
	if len(trajectory.Data) != 1 || trajectory.Data[0].RunID != "run_1_timeline" || len(trajectory.Data[0].Annotations) != 1 || trajectory.Data[0].Annotations[0].Target.ID != "item_timeline_first_answer" {
		t.Fatalf("feedback did not reach the saved reply: %+v", trajectory.Data)
	}
	writeTerminalInput(t, terminal, "/copy-last\r")
	waitForVisibleTerminalText(t, terminal, "copied the last reply")
	// A new Run must extend the same loaded history. One trip to the top
	// reaches the oldest turn without going through the intervening pages.
	writeTerminalInput(t, terminal, "Continue after paging\r")
	waitForVisibleTerminalText(t, terminal, "Continue after paging", "Beta", "completed")
	writeTerminalInput(t, terminal, top)
	waitForVisibleTerminalText(t, terminal, firstRequest, firstAnswer)
	writeTerminalInput(t, terminal, "\x1b[1;5F")
	waitForVisibleTerminalText(t, terminal, "Continue after paging", "Beta")
	writeTerminalInput(t, terminal, "/rollback\r")
	waitForVisibleTerminalText(t, terminal, "Go back to before", "search prompts", middleRequest)
	writeTerminalInput(t, terminal, "long run")
	waitForVisibleTerminalText(t, terminal, "❯ long run", "❯ "+middleRequest)
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Go back to before “"+middleRequest, "Remove 3 turns", "returns to your draft")
	writeTerminalInput(t, terminal, "\x1b[B\r")
	waitForVisibleTerminalText(t, terminal, "3 turns removed", "2 attachments restored", "2 attachments · alt+x manage", middleRequest, evidenceLabel)
	remaining, err := client.ListRuns(t.Context(), protocol.ListRunsRequest{SessionID: sessionID, IncludeChildren: true})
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

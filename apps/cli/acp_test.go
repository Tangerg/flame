package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestProductionACPAgent(t *testing.T) {
	binary := standaloneBinary(t)
	fixture := t.Context()
	const cancelPrompt = "ACP streaming cancellation probe"
	const fragment = "visible before cancellation"
	providerStopped := make(chan struct{}, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		var request struct {
			Stream   bool             `json:"stream"`
			Messages jsontext.Value   `json:"messages"`
			Tools    []jsontext.Value `json:"tools"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Error(err)
			return
		}
		if request.Stream && len(request.Tools) > 0 && bytes.Contains(request.Messages, []byte(cancelPrompt)) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"id\":\"chatcmpl_cancel\",\"object\":\"chat.completion.chunk\",\"model\":\"deepseek-chat\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":%q},\"finish_reason\":null}]}\n\n", fragment)
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				select {
				case providerStopped <- struct{}{}:
				case <-fixture.Done():
				}
			case <-fixture.Done():
			}
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		runtimefixture.ServeDelegatedApproval(w, r)
	}))
	t.Cleanup(provider.Close)
	environment := terminalTestEnvironment(t, map[string]string{
		"FLAME_PROVIDER": "deepseek", "FLAME_MODEL": "deepseek-chat",
		"FLAME_BASEURL": provider.URL, "FLAME_APIKEY": "test-key",
		"FLAME_RUNTIME_CONFIG_DIR": t.TempDir(), "FLAME_RUNTIME_TOKEN": "",
	})
	remote := runtimefixture.StartService(t, t.TempDir(), environment)
	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+remote.Endpoint, "FLAME_RUNTIME_TOKEN="+remote.Token)
	workspace := t.TempDir()

	updates := make(chan *acp.SessionNotification, 128)
	permissions := make(chan *acp.RequestPermissionRequest, 4)
	var holdPermission atomic.Bool
	client, err := acp.NewClient(&acp.ClientConfig{
		SessionUpdate: func(ctx context.Context, _ *acp.ClientConn, note *acp.SessionNotification) {
			select {
			case updates <- note:
			case <-ctx.Done():
			}
		},
		RequestPermission: func(ctx context.Context, _ *acp.ClientConn, request *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
			select {
			case permissions <- request:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if holdPermission.Load() {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			for _, option := range request.Options {
				if option.Kind == acp.PermissionOptionKindAllowOnce {
					return &acp.RequestPermissionResponse{Outcome: &acp.SelectedPermissionOutcome{OptionID: option.OptionID}}, nil
				}
			}
			return nil, errors.New("permission request has no allow-once option")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	connect := func(t *testing.T, ctx context.Context) *acp.ClientConn {
		t.Helper()
		return connectACPBinary(t, ctx, client, binary, workspace, environment)
	}
	open := func(t *testing.T, ctx context.Context, conn *acp.ClientConn, cwd string) *acp.ClientSession {
		t.Helper()
		session, _, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: cwd, MCPServers: []acp.MCPServer{}})
		if err != nil {
			t.Fatalf("create ACP session: %v", err)
		}
		return session
	}
	checkRun := func(t *testing.T, session *acp.ClientSession, status protocol.RunStatus, outcome runoutcome.Kind) {
		t.Helper()
		runs := decodeCommandJSON[struct {
			Items []struct {
				Status  protocol.RunStatus `json:"status"`
				Outcome struct {
					Kind runoutcome.Kind `json:"kind"`
				} `json:"outcome"`
			} `json:"items"`
		}](t, runTestBinary(t, binary, environment, "runs", "ls", "--session", string(session.ID()), "--json"), "ACP run")
		if len(runs.Items) != 1 || runs.Items[0].Status != status || runs.Items[0].Outcome.Kind != outcome {
			t.Fatalf("durable run for session %s = %+v, want %s with outcome %q", session.ID(), runs.Items, status, outcome)
		}
	}
	scenario := func(name string, exercise func(*testing.T, context.Context)) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			exercise(t, ctx)
		})
	}
	scenario("approve and replay a delegated turn", func(t *testing.T, ctx context.Context) {
		conn := connect(t, ctx)
		info, _ := conn.Negotiated().AgentInfo.Get()
		if info.Name != "flame" {
			t.Fatalf("agent info = %+v", info)
		}

		// A session setup request must not install or run editor-supplied commands.
		if _, _, err := conn.NewSession(ctx, &acp.NewSessionRequest{
			Cwd: workspace, MCPServers: []acp.MCPServer{&acp.MCPServerStdio{
				Name: "unapproved", Command: filepath.Join(workspace, "mcp-server"), Args: []string{}, Env: []acp.EnvVariable{},
			}},
		}); !errors.Is(err, &acp.Error{Code: acp.ErrorCodeInvalidParams}) {
			t.Fatalf("session with a client-supplied MCP server = %v", err)
		}

		session := open(t, ctx, conn, workspace)
		padded := filepath.Join(t.TempDir(), "workspace ")
		if err := os.Mkdir(padded, 0700); err != nil {
			t.Fatal(err)
		}
		listOnly := open(t, ctx, conn, padded)
		paddedPage, err := conn.ListSessions(ctx, &acp.ListSessionsRequest{Cwd: acp.OptValue(padded)})
		if err != nil || len(paddedPage.Sessions) != 1 || paddedPage.Sessions[0].SessionID != listOnly.ID() {
			t.Fatalf("list ACP sessions in workspace with trailing space = %+v, %v", paddedPage, err)
		}
		page, err := conn.ListSessions(ctx, &acp.ListSessionsRequest{Cwd: acp.OptValue(workspace)})
		if err != nil || len(page.Sessions) != 1 || page.Sessions[0].SessionID != session.ID() {
			t.Fatalf("list ACP sessions = %+v, %v", page, err)
		}

		const resourceName, resourceURI, closingText = "Reference", "https://example.invalid/reference", "  finish here  "
		reply, err := sendACPPrompt(t, ctx, session,
			&acp.TextContent{Text: runtimefixture.DelegateApprovalProbe},
			&acp.ResourceLink{Name: resourceName, URI: resourceURI},
			&acp.TextContent{Text: closingText},
		).Wait(ctx)
		if err != nil || reply.StopReason != acp.StopReasonEndTurn {
			t.Fatalf("approved ACP prompt = %+v, %v", reply, err)
		}

		rpc, err := runtimeclient.Connect(ctx, remote.RemoteConfig)
		if err != nil {
			t.Fatal(err)
		}
		defer rpc.Close()
		saved, err := rpc.GetSession(ctx, protocol.GetSessionRequest{SessionID: string(session.ID())})
		if err != nil {
			t.Fatal(err)
		}
		items, err := rpc.ListItems(ctx, protocol.ListItemsRequest{SessionKey: protocol.SessionKey{SessionID: saved.ID, HistoryID: saved.HistoryID}})
		if err != nil {
			t.Fatal(err)
		}
		var got []protocol.Block
		for _, item := range items.Data {
			if item.Kind == protocol.ItemUser {
				got = item.Body.Blocks
				break
			}
		}
		want := []protocol.Block{
			{Kind: protocol.BlockText, Text: runtimefixture.DelegateApprovalProbe},
			{Kind: protocol.BlockText, Text: "Reference: " + resourceName + "\n" + resourceURI},
			{Kind: protocol.BlockText, Text: closingText},
		}
		if !slices.Equal(got, want) {
			t.Fatalf("persisted ACP content = %+v, want %+v", got, want)
		}
		permission := receiveACP(t, ctx, permissions)
		if permission.SessionID != session.ID() {
			t.Fatalf("permission session = %s, want %s", permission.SessionID, session.ID())
		}
		turn := drainACPUpdates(updates, session.ID())
		if text := acpAssistantText(turn); text != "root complete" {
			t.Fatalf("ACP assistant chunks = %q", text)
		}
		if !slices.ContainsFunc(turn, func(update acp.SessionUpdate) bool {
			change, ok := update.(*acp.ToolCallUpdate)
			if !ok {
				return false
			}
			status, _ := change.Status.Get()
			content, _ := change.Content.Get()
			return change.ToolCallID == permission.ToolCall.ToolCallID && status == acp.ToolCallStatusCompleted &&
				slices.ContainsFunc(content, func(entry acp.ToolCallContent) bool {
					result, ok := entry.(*acp.Content)
					return ok && strings.Contains(acpContentText(result.Content), "approved")
				})
		}) {
			t.Fatalf("ACP tool result did not complete the approved call %s", permission.ToolCall.ToolCallID)
		}

		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		conn = connect(t, ctx)
		if _, _, err := conn.LoadSession(ctx, &acp.LoadSessionRequest{
			SessionID: session.ID(), Cwd: t.TempDir(), MCPServers: []acp.MCPServer{},
		}); !errors.Is(err, &acp.Error{Code: acp.ErrorCodeInvalidParams}) {
			t.Fatalf("load with a different cwd = %v", err)
		}
		if _, _, err := conn.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: session.ID(), Cwd: workspace, MCPServers: []acp.MCPServer{}}); err != nil {
			t.Fatalf("load ACP session after restart: %v", err)
		}
		replay := drainACPUpdates(updates, session.ID())
		if text := acpAssistantText(replay); text != "root complete" {
			t.Fatalf("replayed ACP assistant chunks = %q", text)
		}
		var replayedPrompt strings.Builder
		for _, update := range replay {
			if message, ok := update.(*acp.UserMessageChunk); ok {
				replayedPrompt.WriteString(acpContentText(message.Content))
			}
		}
		wantPrompt := strings.Join([]string{runtimefixture.DelegateApprovalProbe, "Reference: " + resourceName + "\n" + resourceURI, closingText}, "\n\n")
		if replayedPrompt.String() != wantPrompt {
			t.Fatalf("replayed ACP prompt = %q, want %q", replayedPrompt.String(), wantPrompt)
		}
		if _, _, err := conn.ResumeSession(ctx, &acp.ResumeSessionRequest{
			SessionID: session.ID(), Cwd: workspace, MCPServers: []acp.MCPServer{},
		}); err != nil {
			t.Fatalf("resume ACP session: %v", err)
		}
		if updates := drainACPUpdates(updates, session.ID()); len(updates) != 0 {
			t.Fatalf("resuming an ACP session replayed %d updates", len(updates))
		}
	})
	scenario("cancel streamed output", func(t *testing.T, ctx context.Context) {
		conn := connect(t, ctx)
		streaming := open(t, ctx, conn, workspace)
		turn := sendACPPrompt(t, ctx, streaming, &acp.TextContent{Text: cancelPrompt})
		for {
			note := receiveACP(t, ctx, updates)
			update, ok := note.Update.(*acp.AgentMessageChunk)
			if note.SessionID == streaming.ID() && ok && acpContentText(update.Content) == fragment {
				break
			}
		}
		cancelACPTurn(t, ctx, turn)
		receiveACP(t, ctx, providerStopped)

		checkRun(t, streaming, protocol.RunStatusFinished, runoutcome.Canceled)
	})
	holdPermission.Store(true)
	scenario("cancel a parked permission", func(t *testing.T, ctx context.Context) {
		conn := connect(t, ctx)
		waiting := open(t, ctx, conn, workspace)
		turn := sendACPPrompt(t, ctx, waiting, &acp.TextContent{Text: runtimefixture.DelegateApprovalProbe})
		if request := receiveACP(t, ctx, permissions); request.SessionID != waiting.ID() {
			t.Fatalf("permission session = %s, want %s", request.SessionID, waiting.ID())
		}
		cancelACPTurn(t, ctx, turn)
		checkRun(t, waiting, protocol.RunStatusFinished, runoutcome.Canceled)
	})
	scenario("disconnect while permission is pending", func(t *testing.T, ctx context.Context) {
		conn := connect(t, ctx)
		detached := open(t, ctx, conn, workspace)
		turn := sendACPPrompt(t, ctx, detached, &acp.TextContent{Text: runtimefixture.DelegateApprovalProbe})
		promptClosed := make(chan error, 1)
		go func() {
			_, err := turn.Wait(ctx)
			promptClosed <- err
		}()
		select {
		case request := <-permissions:
			if request.SessionID != detached.ID() {
				t.Fatalf("detached permission session = %s, want %s", request.SessionID, detached.ID())
			}
		case err := <-promptClosed:
			t.Fatalf("detached prompt finished before requesting permission: %v", err)
		case <-ctx.Done():
			t.Fatalf("waiting for permission before detaching: %v", ctx.Err())
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}

		if err := receiveACP(t, ctx, promptClosed); err == nil {
			t.Fatal("disconnected editor received a prompt result")
		}
		checkRun(t, detached, protocol.RunStatusWaiting, "")
	})
}

func serveAssistantTextBlocks(t *testing.T, continueReply <-chan struct{}) string {
	t.Helper()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		send := func(kind, data string) { _, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data) }
		send("message_start", `{"type":"message_start","message":{"id":"reply","type":"message","role":"assistant","model":"claude-opus-5","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`)
		sendBlock := func(index int, text string) {
			send("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"text","text":""}}`, index))
			send("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"text_delta","text":%q}}`, index, text))
			send("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, index))
		}
		sendBlock(0, "Alpha")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
			return
		}
		select {
		case <-continueReply:
		case <-r.Context().Done():
			return
		}
		sendBlock(1, "Beta")
		send("message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`)
		send("message_stop", `{"type":"message_stop"}`)
	}))
	t.Cleanup(provider.Close)
	return provider.URL
}

func TestACPCompletesAndReopensMultipleAssistantTextBlocks(t *testing.T) {
	binary := standaloneBinary(t)
	continueReply := make(chan struct{})
	provider := serveAssistantTextBlocks(t, continueReply)
	environment := terminalTestEnvironment(t, map[string]string{
		"FLAME_PROVIDER": "anthropic", "FLAME_MODEL": "claude-opus-5",
		"FLAME_BASEURL": provider, "FLAME_APIKEY": "test-key",
		"FLAME_RUNTIME_CONFIG_DIR": t.TempDir(), "FLAME_RUNTIME_TOKEN": "",
	})
	remote := runtimefixture.StartService(t, t.TempDir(), environment)
	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+remote.Endpoint, "FLAME_RUNTIME_TOKEN="+remote.Token)
	workspace := t.TempDir()
	updates := make(chan *acp.SessionNotification, 32)
	client, err := acp.NewClient(&acp.ClientConfig{
		SessionUpdate: func(ctx context.Context, _ *acp.ClientConn, note *acp.SessionNotification) {
			select {
			case updates <- note:
			case <-ctx.Done():
			}
		},
		RequestPermission: func(context.Context, *acp.ClientConn, *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
			return nil, errors.New("the text-only fixture requested permission")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	conn := connectACPBinary(t, ctx, client, binary, workspace, environment)
	session, _, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: workspace, MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	turn := sendACPPrompt(t, ctx, session, &acp.TextContent{Text: "Return two text blocks."})
	for {
		note := receiveACP(t, ctx, updates)
		if chunk, ok := note.Update.(*acp.AgentMessageChunk); note.SessionID == session.ID() && ok {
			if first := acpContentText(chunk.Content); first != "Alpha" {
				t.Fatalf("first preview = %q", first)
			}
			break
		}
	}
	close(continueReply)
	if reply, err := turn.Wait(ctx); err != nil || reply.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("two-block ACP prompt = %+v, %v", reply, err)
	}
	if remainder := acpAssistantText(drainACPUpdates(updates, session.ID())); remainder != "Beta" {
		t.Fatalf("remaining ACP output = %q, want Beta", remainder)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	conn = connectACPBinary(t, ctx, client, binary, workspace, environment)
	if _, _, err := conn.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: session.ID(), Cwd: workspace, MCPServers: []acp.MCPServer{}}); err != nil {
		t.Fatal(err)
	}
	if replay := acpAssistantText(drainACPUpdates(updates, session.ID())); replay != "AlphaBeta" {
		t.Fatalf("reopened output = %q, want AlphaBeta", replay)
	}
}

func connectACPBinary(t *testing.T, ctx context.Context, client *acp.Client, binary, workspace string, environment []string) *acp.ClientConn {
	t.Helper()
	command := exec.Command(binary, "acp")
	command.Dir, command.Env, command.Stderr = workspace, environment, os.Stderr
	conn, err := client.Connect(ctx, acp.NewCommandTransport(&acp.CommandConfig{Command: command}))
	if err != nil {
		t.Fatalf("initialize flame acp: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return conn
}

func sendACPPrompt(t *testing.T, ctx context.Context, session *acp.ClientSession, blocks ...acp.ContentBlock) *acp.PromptTurn {
	t.Helper()
	turn, err := session.Prompt(ctx, &acp.PromptParams{Prompt: blocks})
	if err != nil {
		t.Fatalf("send ACP prompt: %v", err)
	}
	return turn
}

func cancelACPTurn(t *testing.T, ctx context.Context, turn *acp.PromptTurn) {
	t.Helper()
	if err := turn.Cancel(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if reply, err := turn.Wait(ctx); err != nil || reply.StopReason != acp.StopReasonCancelled {
		t.Fatalf("cancelled ACP prompt = %+v, %v", reply, err)
	}
}

func receiveACP[T any](t *testing.T, ctx context.Context, events <-chan T) T {
	t.Helper()
	select {
	case value := <-events:
		return value
	case <-ctx.Done():
		t.Fatalf("waiting for ACP event: %v", ctx.Err())
		var zero T
		return zero
	}
}

func drainACPUpdates(events <-chan *acp.SessionNotification, session acp.SessionID) (updates []acp.SessionUpdate) {
	for {
		select {
		case note := <-events:
			if note.SessionID == session {
				updates = append(updates, note.Update)
			}
		default:
			return updates
		}
	}
}

func acpAssistantText(updates []acp.SessionUpdate) string {
	var text strings.Builder
	for _, update := range updates {
		if chunk, ok := update.(*acp.AgentMessageChunk); ok {
			text.WriteString(acpContentText(chunk.Content))
		}
	}
	return text.String()
}

func acpContentText(content acp.ContentBlock) string {
	if text, ok := content.(*acp.TextContent); ok {
		return text.Text
	}
	return ""
}

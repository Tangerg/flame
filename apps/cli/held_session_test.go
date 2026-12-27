package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

const (
	unansweredPrompt = "record the review"
	nextPrompt       = "then go on"
)

// startUnansweredRuntime gives the model an external Tool that never answers, so
// that a Run which calls it leaves its Session held.
func startUnansweredRuntime(t *testing.T) (hostedTestRuntime, *runtimebinding.Connection) {
	t.Helper()
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeInteractiveModel))
	t.Cleanup(provider.Close)
	hosted := startTestRuntime(t, provider.URL)
	connection := observePTYRuntime(t, hosted.remote)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	policy, err := connection.GetApprovalMode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeYolo, Version: policy.Version}); err != nil {
		t.Fatal(err)
	}
	changes, err := connection.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicMCP}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := connection.CreateServer(ctx, protocol.MCPServerDraft{
		Name: runtimefixture.ExternalServer, Enabled: true, HandshakeMS: 5000,
		Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: runtimefixture.UnansweredServer(t)},
	}); err != nil {
		t.Fatal(err)
	}
	var servers []protocol.MCPServer
	for _, err := range changes {
		if err != nil {
			t.Fatalf("external server = %+v: %v", servers, err)
		}
		if servers, err = connection.Servers(ctx); err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(servers, func(server protocol.MCPServer) bool {
			return server.Name == runtimefixture.ExternalServer && server.State == protocol.MCPServerReady
		}) {
			return hosted, connection
		}
	}
	t.Fatalf("external server = %+v: %v", servers, context.Cause(ctx))
	return hostedTestRuntime{}, nil
}

func requireHeldSession(t *testing.T, connection *runtimebinding.Connection) conversation.Session {
	t.Helper()
	snapshot := readPTYSession(t, connection)
	if len(snapshot.Items.Runs) != 1 || snapshot.Items.Runs[0].Outcome.Kind != runoutcome.Lost || len(snapshot.Info.Current.Unresolved) != 1 {
		t.Fatalf("session after an unanswered action = %+v, runs = %+v", snapshot.Session(), snapshot.Items.Runs)
	}
	return snapshot.Session()
}

func requireContinuedSession(t *testing.T, connection *runtimebinding.Connection) {
	t.Helper()
	snapshot := waitForFinishedRuns(t, connection, readPTYSession(t, connection).Info.ID, 2)
	if snapshot.Items.Runs[1].Outcome.Kind != runoutcome.Completed || len(snapshot.Info.Current.Unresolved) != 0 {
		t.Fatalf("continued session = %+v, runs = %+v", snapshot.Session(), snapshot.Items.Runs)
	}
	var sent int
	for _, block := range snapshot.Transcript() {
		if block.Kind == conversation.BlockUser && block.Text == nextPrompt {
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("the next message was sent %d times", sent)
	}
}

func TestInteractiveSessionContinuesOnceItsUnknownActionIsChecked(t *testing.T) {
	requirePTY(t)
	hosted, connection := startUnansweredRuntime(t)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, unansweredPrompt+"\r")
	waitForVisibleTerminalText(t, session, "result unknown", "enter continue")
	requireHeldSession(t, connection)

	writeTerminalInput(t, session, nextPrompt+"\r")
	waitForVisibleTerminalText(t, session, "Continue this session?", "This action may have taken effect", "Continue")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "❯ "+nextPrompt, "enter continue")
	held := requireHeldSession(t, connection)

	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Continue this session?")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	watch, err := connection.ObserveSession(ctx, held.ID)
	if err != nil {
		t.Fatal(err)
	}
	acknowledgement, release := link.holdReply(t, "sessions.acknowledgeEffects")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForHeldRequest(t, acknowledgement)
	// A later title proves the terminal has seen the release while the
	// acknowledgement is still in flight. Enter cannot queue another copy.
	released := waitForSessionUpdate(t, watch, func(view conversation.View) bool {
		return !view.Session().Held()
	})
	title := "Action checked"
	if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: held.ID, Version: released.Info.Version, Title: &title,
	}); err != nil {
		t.Fatal(err)
	}
	pending := waitForVisibleTerminalText(t, session, title, "❯ "+nextPrompt, "continuing the session")
	if rows := strings.Join(pending.Rows(), "\n"); strings.Contains(rows, "enter queue") || strings.Contains(rows, "enter send") || strings.Contains(rows, "enter continue") {
		t.Fatalf("offered to submit a draft before its acknowledgement:\n%s", rows)
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "wait for the current session change", "❯ "+nextPrompt)
	release()
	waitForVisibleTerminalText(t, session, "branch completed", "Ask flame")
	requireContinuedSession(t, connection)
	quitInteractiveSession(t, session)
}

func TestScriptContinuesAHeldSessionExplicitly(t *testing.T) {
	hosted, connection := startUnansweredRuntime(t)
	environment := append(terminalTestEnvironment(t, nil), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	refused := func(want string, arguments ...string) {
		t.Helper()
		command := exec.CommandContext(t.Context(), standaloneBinary(t), arguments...)
		command.Env = environment
		if output, err := command.CombinedOutput(); err == nil || !strings.Contains(string(output), want) {
			t.Fatalf("flame %s = %v, want %q:\n%s", strings.Join(arguments, " "), err, want, output)
		}
	}
	refused("the result of an action is unknown", "--workspace", hosted.workspace, "run", unansweredPrompt)
	id := requireHeldSession(t, connection).ID
	refused("flame sessions acknowledge "+id, "run", "--session", id, nextPrompt)
	refused("This action may have taken effect", "sessions", "acknowledge", id)
	requireHeldSession(t, connection)

	runTestBinary(t, standaloneBinary(t), environment, "sessions", "acknowledge", id, "--yes")
	if output := runTestBinary(t, standaloneBinary(t), environment, "run", "--session", id, nextPrompt); !strings.Contains(string(output), "branch completed") {
		t.Fatalf("continued run = %s", output)
	}
	requireContinuedSession(t, connection)
}

func TestACPEditorIsAskedBeforeAHeldSessionContinues(t *testing.T) {
	hosted, connection := startUnansweredRuntime(t)
	environment := append(terminalTestEnvironment(t, nil), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	updates := make(chan *acp.SessionNotification, 128)
	questions := make(chan *acp.RequestPermissionRequest, 4)
	decisions := make(chan acp.PermissionOptionKind, 2)
	client, err := acp.NewClient(&acp.ClientConfig{
		SessionUpdate: func(_ context.Context, _ *acp.ClientConn, note *acp.SessionNotification) { updates <- note },
		RequestPermission: func(_ context.Context, _ *acp.ClientConn, request *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
			questions <- request
			decision := <-decisions
			for _, option := range request.Options {
				if option.Kind == decision {
					return &acp.RequestPermissionResponse{Outcome: &acp.SelectedPermissionOutcome{OptionID: option.OptionID}}, nil
				}
			}
			return &acp.RequestPermissionResponse{Outcome: &acp.RequestPermissionOutcomeCancelled{}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	conn := connectACPBinary(t, ctx, client, standaloneBinary(t), hosted.workspace, environment)
	session, _, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: hosted.workspace, McpServers: []acp.McpServer{}})
	if err != nil {
		t.Fatal(err)
	}
	if reply, err := sendACPPrompt(t, ctx, session, &acp.TextContent{Text: unansweredPrompt}).Wait(ctx); err == nil {
		t.Fatalf("a turn with an unanswered action = %+v, want a failure", reply)
	}
	requireHeldSession(t, connection)

	decisions <- acp.PermissionOptionKindRejectOnce
	reply, err := sendACPPrompt(t, ctx, session, &acp.TextContent{Text: nextPrompt}).Wait(ctx)
	if err != nil || reply.StopReason != acp.StopReasonRefusal {
		t.Fatalf("declined turn = %+v, %v", reply, err)
	}
	title, _ := receiveACP(t, ctx, questions).ToolCall.Title.Get()
	if title != "Continue this session?" {
		t.Fatalf("question = %q", title)
	}
	requireHeldSession(t, connection)

	drainACPUpdates(updates, session.ID())
	decisions <- acp.PermissionOptionKindAllowOnce
	reply, err = sendACPPrompt(t, ctx, session, &acp.TextContent{Text: nextPrompt}).Wait(ctx)
	if err != nil || reply.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("continued turn = %+v, %v", reply, err)
	}
	if text := acpAssistantText(drainACPUpdates(updates, session.ID())); text != "branch completed" {
		t.Fatalf("continued answer = %q", text)
	}
	requireContinuedSession(t, connection)
}
